/*!
 * Copyright 2026 Thought Machine
 *
 * Project: github.com/thought-machine/cronexpr
 * File: cronexpr_clockshift_test.go
 * License: pick the one which suits you best:
 *   GPL v3 see <https://www.gnu.org/licenses/gpl.html>
 *   APL v2 see <http://www.apache.org/licenses/LICENSE-2.0>
 *
 */

package cronexpr

/******************************************************************************/

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

/******************************************************************************/

var (
	runFirst = ClockShiftPolicy{MissedExecution: MissedExecutionRunAtNextExistingTime, DuplicateExecution: DuplicateExecutionRunFirst}
	runLast  = ClockShiftPolicy{MissedExecution: MissedExecutionRunAtNextExistingTime, DuplicateExecution: DuplicateExecutionRunLast}
)

// transitionDays lists local calendar days on which clocks shift, with the time zone they shift in.
var transitionDays = []struct {
	location string
	day      string
}{
	{"America/New_York", "2026-03-08"},    // forward 02:00 -> 03:00
	{"America/New_York", "2026-11-01"},    // backward 02:00 -> 01:00
	{"Europe/London", "2026-03-29"},       // forward 01:00 -> 02:00
	{"Europe/London", "2026-10-25"},       // backward 02:00 -> 01:00
	{"Australia/Lord_Howe", "2026-10-04"}, // forward 02:00 -> 02:30
	{"Australia/Lord_Howe", "2026-04-05"}, // backward 02:00 -> 01:30
	{"America/Sao_Paulo", "2018-11-04"},   // forward 00:00 -> 01:00
	{"America/Sao_Paulo", "2019-02-16"},   // backward 00:00 -> 23:00 the previous day
}

func loadLocation(t *testing.T, name string) *time.Location {
	loc, err := time.LoadLocation(name)
	require.NoError(t, err)
	return loc
}

func parseRFC3339(t *testing.T, value string, loc *time.Location) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
	return parsed.In(loc)
}

// localNoon returns noon on `date` (YYYY-MM-DD) in `loc`. Unlike midnight, noon exists on every day.
func localNoon(t *testing.T, date string, loc *time.Location) time.Time {
	parsed, err := time.Parse("2006-01-02", date)
	require.NoError(t, err)
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 12, 0, 0, 0, loc)
}

/******************************************************************************/

func TestNextWithPolicy_ZeroPolicyBehavesLikeNext(t *testing.T) {
	expressions := []string{"0 30 1 * * * *", "0 30 2 * * * *", "0 0 * * * * *", "0 */15 * * * * *", "0 0 0 * * * *"}
	for _, transition := range transitionDays {
		loc := loadLocation(t, transition.location)
		day := localNoon(t, transition.day, loc)
		for _, line := range expressions {
			expr := MustParse(line)
			for from := day.Add(-24 * time.Hour); from.Before(day.Add(48 * time.Hour)); from = from.Add(7 * time.Minute) {
				require.True(t, expr.Next(from).Equal(expr.NextWithPolicy(from, ClockShiftPolicy{})),
					"%s %q from %v", transition.location, line, from)
			}
		}
	}
}

func TestNextWithPolicy_FrequentExpressionsAreUnaffected(t *testing.T) {
	expressions := []string{"0 * * * * * *", "0 */15 * * * * *", "0 0,30 1,2 * * * *", "*/30 0 * * * * *"}
	for _, transition := range transitionDays {
		loc := loadLocation(t, transition.location)
		day := localNoon(t, transition.day, loc)
		for _, line := range expressions {
			expr := MustParse(line)
			for _, policy := range []ClockShiftPolicy{runFirst, runLast} {
				for from := day.Add(-24 * time.Hour); from.Before(day.Add(48 * time.Hour)); from = from.Add(11 * time.Minute) {
					require.True(t, expr.Next(from).Equal(expr.NextWithPolicy(from, policy)),
						"%s %q from %v", transition.location, line, from)
				}
			}
		}
	}
}

/******************************************************************************/

func TestNextNWithPolicy(t *testing.T) {
	testCases := []struct {
		name     string
		location string
		line     string
		policy   ClockShiftPolicy
		from     string
		expected []string
	}{
		// Forward shifts
		{
			name:     "SkippedExecutionRunsAtShift",
			location: "America/New_York", line: "0 30 2 * * * *", policy: runFirst,
			from:     "2026-03-07T12:00:00-05:00",
			expected: []string{"2026-03-08T03:00:00-04:00", "2026-03-09T02:30:00-04:00"},
		},
		{
			name:     "SkippedExecutionWithoutMissedPolicyIsOmitted",
			location: "America/New_York", line: "0 30 2 * * * *",
			policy:   ClockShiftPolicy{DuplicateExecution: DuplicateExecutionRunFirst},
			from:     "2026-03-07T12:00:00-05:00",
			expected: []string{"2026-03-09T02:30:00-04:00"},
		},
		{
			name:     "ExecutionsAroundTheSkippedWindowAreKept",
			location: "America/New_York", line: "0 30 1,2,4 * * * *", policy: runFirst,
			from:     "2026-03-08T00:00:00-05:00",
			expected: []string{"2026-03-08T01:30:00-05:00", "2026-03-08T03:00:00-04:00", "2026-03-08T04:30:00-04:00", "2026-03-09T01:30:00-04:00"},
		},
		{
			name:     "MidnightOnTheFollowingDayIsKept",
			location: "America/New_York", line: "0 0 0,2 * * * *", policy: runFirst,
			from:     "2026-03-08T00:30:00-05:00",
			expected: []string{"2026-03-08T03:00:00-04:00", "2026-03-09T00:00:00-04:00", "2026-03-09T02:00:00-04:00"},
		},
		{
			name:     "HourlyExecutionSkippedByShiftMergesWithTheNextOne",
			location: "America/New_York", line: "0 0 * * * * *", policy: runFirst,
			from:     "2026-03-08T00:30:00-05:00",
			expected: []string{"2026-03-08T01:00:00-05:00", "2026-03-08T03:00:00-04:00", "2026-03-08T04:00:00-04:00"},
		},
		{
			name:     "SkippedWindowAtMidnight",
			location: "America/Sao_Paulo", line: "0 30 0 * * * *", policy: runFirst,
			from:     "2018-11-03T12:00:00-03:00",
			expected: []string{"2018-11-04T01:00:00-02:00", "2018-11-05T00:30:00-02:00"},
		},
		{
			name:     "HalfHourShiftSkippedExecution",
			location: "Australia/Lord_Howe", line: "0 10 2 * * * *", policy: runFirst,
			from:     "2026-10-03T12:00:00+10:30",
			expected: []string{"2026-10-04T02:30:00+11:00", "2026-10-05T02:10:00+11:00"},
		},
		{
			name:     "HalfHourShiftExecutionAfterTheSkippedWindow",
			location: "Australia/Lord_Howe", line: "0 31 2 * * * *", policy: runFirst,
			from:     "2026-10-03T12:00:00+10:30",
			expected: []string{"2026-10-04T02:31:00+11:00", "2026-10-05T02:31:00+11:00"},
		},
		// Backward shifts
		{
			name:     "RunFirstKeepsTheFirstPass",
			location: "America/New_York", line: "0 30 1 * * * *", policy: runFirst,
			from:     "2026-10-31T12:00:00-04:00",
			expected: []string{"2026-11-01T01:30:00-04:00", "2026-11-02T01:30:00-05:00"},
		},
		{
			name:     "RunLastKeepsTheSecondPass",
			location: "America/New_York", line: "0 30 1 * * * *", policy: runLast,
			from:     "2026-10-31T12:00:00-04:00",
			expected: []string{"2026-11-01T01:30:00-05:00", "2026-11-02T01:30:00-05:00"},
		},
		{
			name:     "DuplicateWithoutDuplicatePolicyRunsTwice",
			location: "America/New_York", line: "0 30 1 * * * *",
			policy:   ClockShiftPolicy{MissedExecution: MissedExecutionRunAtNextExistingTime},
			from:     "2026-10-31T12:00:00-04:00",
			expected: []string{"2026-11-01T01:30:00-04:00", "2026-11-01T01:30:00-05:00", "2026-11-02T01:30:00-05:00"},
		},
		{
			name:     "RunFirstKeepsLaterExecutionsOnTheSameDay",
			location: "America/New_York", line: "0 30 1,3 * * * *", policy: runFirst,
			from:     "2026-10-31T12:00:00-04:00",
			expected: []string{"2026-11-01T01:30:00-04:00", "2026-11-01T03:30:00-05:00", "2026-11-02T01:30:00-05:00"},
		},
		{
			name:     "RunFirstHourly",
			location: "America/New_York", line: "0 0 * * * * *", policy: runFirst,
			from:     "2026-11-01T00:30:00-04:00",
			expected: []string{"2026-11-01T01:00:00-04:00", "2026-11-01T02:00:00-05:00"},
		},
		{
			name:     "RunLastHourly",
			location: "America/New_York", line: "0 0 * * * * *", policy: runLast,
			from:     "2026-11-01T00:30:00-04:00",
			expected: []string{"2026-11-01T01:00:00-05:00", "2026-11-01T02:00:00-05:00"},
		},
		{
			name:     "RunFirstFromInsideTheSecondPass",
			location: "America/New_York", line: "0 30 1 * * * *", policy: runFirst,
			from:     "2026-11-01T01:10:00-05:00",
			expected: []string{"2026-11-02T01:30:00-05:00"},
		},
		{
			name:     "RunLastFromInsideTheFirstPass",
			location: "America/New_York", line: "0 30 1 * * * *", policy: runLast,
			from:     "2026-11-01T01:45:00-04:00",
			expected: []string{"2026-11-01T01:30:00-05:00", "2026-11-02T01:30:00-05:00"},
		},
		{
			name:     "HalfHourShiftRunFirst",
			location: "Australia/Lord_Howe", line: "0 45 1 * * * *", policy: runFirst,
			from:     "2026-04-04T12:00:00+11:00",
			expected: []string{"2026-04-05T01:45:00+11:00", "2026-04-06T01:45:00+10:30"},
		},
		{
			name:     "HalfHourShiftRunLast",
			location: "Australia/Lord_Howe", line: "0 45 1 * * * *", policy: runLast,
			from:     "2026-04-04T12:00:00+11:00",
			expected: []string{"2026-04-05T01:45:00+10:30", "2026-04-06T01:45:00+10:30"},
		},
		{
			name:     "RepeatedWindowBeforeMidnightRunLast",
			location: "America/Sao_Paulo", line: "0 30 23 * * * *", policy: runLast,
			from:     "2019-02-16T12:00:00-02:00",
			expected: []string{"2019-02-16T23:30:00-03:00", "2019-02-17T23:30:00-03:00"},
		},
		{
			name:     "UTCIsUnaffected",
			location: "UTC", line: "0 30 1 * * * *", policy: runFirst,
			from:     "2026-11-01T00:00:00Z",
			expected: []string{"2026-11-01T01:30:00Z", "2026-11-02T01:30:00Z"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			loc := loadLocation(t, tc.location)
			from := parseRFC3339(t, tc.from, loc)

			actual := MustParse(tc.line).NextNWithPolicy(from, uint(len(tc.expected)), tc.policy)

			require.Len(t, actual, len(tc.expected))
			for i, expected := range tc.expected {
				require.Truef(t, parseRFC3339(t, expected, loc).Equal(actual[i]),
					"execution %d: expected %s, got %s", i, expected, actual[i].Format(time.RFC3339))
				require.Equal(t, loc, actual[i].Location())
			}
		})
	}
}

/******************************************************************************/

func TestNextWithPolicy_DailyExpressionsRunExactlyOnceOnTransitionDays(t *testing.T) {
	for _, transition := range transitionDays {
		loc := loadLocation(t, transition.location)
		day := localNoon(t, transition.day, loc)
		// Start from the end of the previous day, as midnight itself may not exist.
		start := time.Date(day.Year(), day.Month(), day.Day()-1, 23, 59, 59, 0, loc)
		for hour := 0; hour < 24; hour++ {
			for _, minute := range []int{0, 15, 30, 45} {
				line := fmt.Sprintf("0 %d %d * * * *", minute, hour)
				expr := MustParse(line)
				for name, policy := range map[string]ClockShiftPolicy{"RunFirst": runFirst, "RunLast": runLast} {
					executions := 0
					for next := expr.NextWithPolicy(start, policy); sameLocalDay(next, day); next = expr.NextWithPolicy(next, policy) {
						executions++
					}
					require.Equal(t, 1, executions, "%s %s %q with %s", transition.location, transition.day, line, name)
				}
			}
		}
	}
}

func sameLocalDay(t time.Time, day time.Time) bool {
	y, m, d := t.Date()
	dy, dm, dd := day.Date()
	return y == dy && m == dm && d == dd
}

/******************************************************************************/

func TestForwardShift(t *testing.T) {
	testCases := []struct {
		name       string
		location   string
		day        string
		ok         bool
		transition string
		gapStart   int
		gapEnd     int
	}{
		{"HourShift", "America/New_York", "2026-03-08", true, "2026-03-08T03:00:00-04:00", 2 * 3600, 3 * 3600},
		{"HourShiftAtMidnight", "America/Sao_Paulo", "2018-11-04", true, "2018-11-04T01:00:00-02:00", 0, 3600},
		{"HalfHourShift", "Australia/Lord_Howe", "2026-10-04", true, "2026-10-04T02:30:00+11:00", 2 * 3600, 2*3600 + 1800},
		{"EuropeanShift", "Europe/London", "2026-03-29", true, "2026-03-29T02:00:00+01:00", 3600, 2 * 3600},
		{"BackwardShift", "America/New_York", "2026-11-01", false, "", 0, 0},
		{"NoShift", "America/New_York", "2026-06-15", false, "", 0, 0},
		{"DayBeforeShift", "America/New_York", "2026-03-07", false, "", 0, 0},
		{"BoundaryWithoutOffsetChange", "America/Sao_Paulo", "2038-01-19", false, "", 0, 0},
		{"UTC", "UTC", "2026-03-08", false, "", 0, 0},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			loc := loadLocation(t, tc.location)
			day := localNoon(t, tc.day, loc)

			transition, gapStart, gapEnd, ok := forwardShift(day)

			require.Equal(t, tc.ok, ok)
			if !tc.ok {
				return
			}
			require.Truef(t, parseRFC3339(t, tc.transition, loc).Equal(transition), "transition %s", transition)
			require.Equal(t, tc.gapStart, gapStart)
			require.Equal(t, tc.gapEnd, gapEnd)
		})
	}
}
