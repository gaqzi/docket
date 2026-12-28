package backlog_test

import (
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"docket/internal/backlog"

	"github.com/stretchr/testify/require"
)

// told is one reason told of a bead.
type told struct{ bead, reason string }

// addAll adds each to reasons and returns what Add reported of each.
func addAll(reasons *backlog.Reasons, each []told) []bool {
	added := make([]bool, 0, len(each))
	for _, t := range each {
		added = append(added, reasons.Add(t.bead, t.reason))
	}
	return added
}

func TestReasons_Add(t *testing.T) {
	for name, tc := range map[string]struct {
		told []told
		want []bool
	}{
		"keeps a reason once for a bead": {
			told: []told{{"dk-a1", "one"}, {"dk-a1", "two"}, {"dk-a1", "one"}, {"dk-a1", "two"}},
			want: []bool{true, true, false, false},
		},
		"takes the same reason of another bead as new": {
			told: []told{{"dk-a1", "one"}, {"dk-b2", "one"}},
			want: []bool{true, true},
		},
		"keeps five of a bead, and another's besides": {
			told: []told{{"dk-a1", "1"}, {"dk-a1", "2"}, {"dk-a1", "3"}, {"dk-a1", "4"}, {"dk-a1", "5"},
				{"dk-a1", "6"}, {"dk-a1", "7"}, {"dk-b2", "6"}},
			want: []bool{true, true, true, true, true, false, false, true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var reasons backlog.Reasons

			got := addAll(&reasons, tc.told)

			require.Equal(t, tc.want, got, "expected the answers of Add()")
		})
	}
}

// addAtOnce has several goroutines add the same ten reasons of each of the
// beads at once, and returns how often Add reported true.
func addAtOnce(reasons *backlog.Reasons, beads int) int {
	var added atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		wg.Go(func() {
			<-start
			for bead := range beads {
				for reason := range 10 {
					if reasons.Add(strconv.Itoa(bead), strconv.Itoa(reason)) {
						added.Add(1)
					}
				}
			}
		})
	}
	close(start)
	wg.Wait()
	return int(added.Load())
}

// addInRounds is addAtOnce in each of the rounds, every one on a fresh
// Reasons: one round alone often misses a race.
func addInRounds(rounds, beads int) []int {
	added := make([]int, 0, rounds)
	for range rounds {
		var reasons backlog.Reasons
		added = append(added, addAtOnce(&reasons, beads))
	}
	return added
}

func TestReasons_Add_is_safe_for_concurrent_use(t *testing.T) {
	got := addInRounds(20, 1000)

	require.Equal(t, slices.Repeat([]int{5000}, 20), got, "expected Add() to report five of each bead once, in every round")
}
