/*!
 * Copyright 2026 Thought Machine
 *
 * Project: github.com/thought-machine/cronexpr
 * File: cronexpr_clockshift.go
 * License: pick the one which suits you best:
 *   GPL v3 see <https://www.gnu.org/licenses/gpl.html>
 *   APL v2 see <http://www.apache.org/licenses/LICENSE-2.0>
 *
 */

package cronexpr

/******************************************************************************/

import (
	"time"
)

/******************************************************************************/

// MissedExecutionPolicy controls executions whose time falls inside a local time window that is skipped
// when clocks shift forward.
type MissedExecutionPolicy string

// DuplicateExecutionPolicy controls executions whose time falls inside a local time window that is
// repeated when clocks shift backwards.
type DuplicateExecutionPolicy string

const (
	// MissedExecutionNone applies no policy: the execution is skipped for that calendar day.
	MissedExecutionNone MissedExecutionPolicy = ""
	// MissedExecutionRunAtNextExistingTime runs the execution at the first local time after the skipped window.
	MissedExecutionRunAtNextExistingTime MissedExecutionPolicy = "RUN_AT_NEXT_EXISTING_TIME"

	// DuplicateExecutionNone applies no policy: the execution runs on both passes of the repeated window.
	DuplicateExecutionNone DuplicateExecutionPolicy = ""
	// DuplicateExecutionRunFirst runs the execution only on the first pass of the repeated window.
	DuplicateExecutionRunFirst DuplicateExecutionPolicy = "RUN_FIRST"
	// DuplicateExecutionRunLast runs the execution only on the second pass of the repeated window.
	DuplicateExecutionRunLast DuplicateExecutionPolicy = "RUN_LAST"
)

// ClockShiftPolicy configures how executions are calculated around clock shift transitions.
//
// The policy only applies to expressions which run at most once per hour. Expressions which run more
// frequently are unaffected. The zero value applies no policy.
type ClockShiftPolicy struct {
	MissedExecution    MissedExecutionPolicy
	DuplicateExecution DuplicateExecutionPolicy
}

/******************************************************************************/

// NextWithPolicy returns the closest time instant immediately following `fromTime` which matches the cron
// expression `expr`, applying `policy` around clock shift transitions.
//
// With the zero value of ClockShiftPolicy, or for an expression which runs more than once per hour, it
// behaves exactly like Next.
func (expr *Expression) NextWithPolicy(fromTime time.Time, policy ClockShiftPolicy) time.Time {
	if policy == (ClockShiftPolicy{}) || !expr.runsAtMostHourly() {
		return expr.Next(fromTime)
	}
	for {
		t := expr.next(fromTime, policy.MissedExecution)
		if t.IsZero() {
			return t
		}
		resumeAt, discard := discardedPass(t, policy.DuplicateExecution)
		if !discard {
			return t
		}
		// next() starts from the second after fromTime, so this resumes the search exactly at resumeAt.
		fromTime = resumeAt.Add(-time.Second)
	}
}

/******************************************************************************/

// NextNWithPolicy returns a slice of `n` closest time instants immediately following `fromTime` which match
// the cron expression `expr`, applying `policy` around clock shift transitions.
//
// It behaves like NextN, but uses NextWithPolicy to calculate each time instant.
func (expr *Expression) NextNWithPolicy(fromTime time.Time, n uint, policy ClockShiftPolicy) []time.Time {
	nextTimes := make([]time.Time, 0, n)
	for i := uint(0); i < n; i++ {
		fromTime = expr.NextWithPolicy(fromTime, policy)
		if fromTime.IsZero() {
			break
		}
		nextTimes = append(nextTimes, fromTime)
	}
	return nextTimes
}

/******************************************************************************/

// runsAtMostHourly reports whether the expression matches at most one time instant in any hour.
func (expr *Expression) runsAtMostHourly() bool {
	return len(expr.minuteList) == 1 && len(expr.secondList) == 1
}

/******************************************************************************/

// discardedPass reports whether `t` falls on the pass of a repeated local time window which `policy`
// discards. If so, it also returns the instant from which to resume searching.
func discardedPass(t time.Time, policy DuplicateExecutionPolicy) (time.Time, bool) {
	start, end := t.ZoneBounds()
	_, offset := t.Zone()
	switch policy {
	case DuplicateExecutionRunFirst:
		// t is on the second pass if a backward shift happened less than `shift` before it.
		if start.IsZero() {
			return time.Time{}, false
		}
		_, previousOffset := start.Add(-time.Second).Zone()
		shift := time.Duration(previousOffset-offset) * time.Second
		if shift > 0 && t.Before(start.Add(shift)) {
			return start.Add(shift), true
		}
	case DuplicateExecutionRunLast:
		// t is on the first pass if a backward shift happens less than `shift` after it.
		if end.IsZero() {
			return time.Time{}, false
		}
		_, nextOffset := end.Zone()
		shift := time.Duration(offset-nextOffset) * time.Second
		if shift > 0 && !t.Before(end.Add(-shift)) {
			return end, true
		}
	}
	return time.Time{}, false
}

/******************************************************************************/

// nextOnForwardShiftDay looks for the first execution at or after `lowerBound` on `day`, if clocks shift
// forward on that local calendar day. Executions falling inside the skipped window run at the instant the
// clocks shift.
//
// shifts is false if clocks do not shift forward on `day`. found is false if there is no execution left on
// that day.
func (expr *Expression) nextOnForwardShiftDay(day, lowerBound time.Time) (next time.Time, found, shifts bool) {
	transition, gapStart, gapEnd, shifts := forwardShift(day)
	if !shifts {
		return time.Time{}, false, false
	}
	for _, hour := range expr.hourList {
		for _, minute := range expr.minuteList {
			for _, second := range expr.secondList {
				candidate := transition
				if s := hour*3600 + minute*60 + second; s < gapStart || s >= gapEnd {
					candidate = time.Date(day.Year(), day.Month(), day.Day(), hour, minute, second, 0, day.Location())
				}
				if !candidate.Before(lowerBound) {
					return candidate, true, true
				}
			}
		}
	}
	return time.Time{}, false, true
}

// forwardShift returns the instant at which clocks shift forward on `day`'s local calendar day, and the
// skipped window as seconds of that day, from gapStart (inclusive) to gapEnd (exclusive). gapStart is
// negative if the window starts before midnight.
func forwardShift(day time.Time) (transition time.Time, gapStart, gapEnd int, ok bool) {
	// Start from noon on the previous day: it always exists and is before any shift on `day`, so the period it
	// falls in ends at that shift. Midnight would not do, as it may itself fall inside the skipped window.
	previousNoon := time.Date(day.Year(), day.Month(), day.Day()-1, 12, 0, 0, 0, day.Location())
	_, end := previousNoon.ZoneBounds()
	if end.IsZero() {
		return time.Time{}, 0, 0, false
	}
	if y, m, d := end.Date(); y != day.Year() || m != day.Month() || d != day.Day() {
		return time.Time{}, 0, 0, false
	}
	_, before := previousNoon.Zone()
	_, after := end.Zone()
	if after <= before {
		return time.Time{}, 0, 0, false
	}
	// The skipped window ends at the shift instant, as read on the local clock after the shift.
	gapEnd = end.Hour()*3600 + end.Minute()*60 + end.Second()
	return end, gapEnd - (after - before), gapEnd, true
}
