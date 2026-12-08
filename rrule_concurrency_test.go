package rrule

import (
	"reflect"
	"sync"
	"testing"
	"time"
)

// Iteration must not write to the RRule or Set it reads
// (kentonium3/rrule-go#28). Run with -race: the concurrency tests find the
// writes as data races. The order tests find the reordering without it.

func concDate(day int) time.Time {
	return time.Date(2027, 1, day, 9, 0, 0, 0, time.UTC)
}

func newConcRule(t *testing.T) *RRule {
	t.Helper()
	r, err := NewRRule(ROption{Freq: DAILY, Interval: 3, Count: 20, Dtstart: concDate(1)})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// addConcDates adds RDATEs and EXDATEs out of order, so an in-place sort is a
// visible change.
func addConcDates(set *Set) {
	for _, day := range []int{29, 2, 17, 5, 30, 11} {
		set.RDate(concDate(day))
	}
	for _, day := range []int{28, 4, 13, 7} {
		set.ExDate(concDate(day))
	}
}

func newConcSet(t *testing.T) *Set {
	t.Helper()
	set := &Set{}
	set.RRule(newConcRule(t))
	addConcDates(set)
	return set
}

func newConcDatesOnlySet() *Set {
	set := &Set{}
	addConcDates(set)
	return set
}

// iterable is the iteration surface shared by RRule and Set.
type iterable interface {
	All() []time.Time
	Between(after, before time.Time, inc bool) []time.Time
	Before(dt time.Time, inc bool) time.Time
	After(dt time.Time, inc bool) time.Time
}

type iterResults struct {
	all, between, drained []time.Time
	before, after         time.Time
}

func iterateAll(v iterable, iterator func() Next) iterResults {
	var res iterResults
	res.all = v.All()
	res.between = v.Between(concDate(3), concDate(25), true)
	res.before = v.Before(concDate(20), false)
	res.after = v.After(concDate(10), true)
	next := iterator()
	for {
		dt, ok := next()
		if !ok {
			break
		}
		res.drained = append(res.drained, dt)
	}
	return res
}

func ruleIter(r *RRule) func() Next { return r.Iterator }
func setIter(s *Set) func() Next {
	return func() Next { return Next(s.Iterator()) }
}

// runShared starts eight workers together on the shared values, each running
// every iteration method, and checks each result against want.
func runShared(t *testing.T, want []iterResults, shared []iterable, iters []func() Next) {
	t.Helper()
	const workers = 8
	start := make(chan struct{})
	got := make([][]iterResults, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			<-start
			for i := range shared {
				got[w] = append(got[w], iterateAll(shared[i], iters[i]))
			}
		}(w)
	}
	close(start)
	wg.Wait()
	for w := range got {
		for i := range want {
			if !reflect.DeepEqual(got[w][i], want[i]) {
				t.Errorf("worker %d value %d: got %+v, want %+v", w, i, got[w][i], want[i])
			}
		}
	}
}

func TestConcurrentIteration(t *testing.T) {
	t.Run("rrule", func(t *testing.T) {
		expected := newConcRule(t)
		want := []iterResults{iterateAll(expected, ruleIter(expected))}
		shared := newConcRule(t)
		runShared(t, want, []iterable{shared}, []func() Next{ruleIter(shared)})
	})
	t.Run("set", func(t *testing.T) {
		expected := newConcSet(t)
		want := []iterResults{iterateAll(expected, setIter(expected))}
		shared := newConcSet(t)
		runShared(t, want, []iterable{shared}, []func() Next{setIter(shared)})
	})
	t.Run("set without rrule", func(t *testing.T) {
		expected := newConcDatesOnlySet()
		want := []iterResults{iterateAll(expected, setIter(expected))}
		shared := newConcDatesOnlySet()
		runShared(t, want, []iterable{shared}, []func() Next{setIter(shared)})
	})
	t.Run("rrule and a set holding it", func(t *testing.T) {
		expectedSet := newConcSet(t)
		expectedRule := newConcRule(t)
		want := []iterResults{iterateAll(expectedRule, ruleIter(expectedRule)), iterateAll(expectedSet, setIter(expectedSet))}
		rule := newConcRule(t)
		set := &Set{}
		set.RRule(rule)
		addConcDates(set)
		runShared(t, want, []iterable{rule, set}, []func() Next{ruleIter(rule), setIter(set)})
	})
	t.Run("two sets sharing an rrule", func(t *testing.T) {
		expected := newConcSet(t)
		one := iterateAll(expected, setIter(expected))
		want := []iterResults{one, one}
		rule := newConcRule(t)
		a, b := &Set{}, &Set{}
		a.RRule(rule)
		b.RRule(rule)
		addConcDates(a)
		addConcDates(b)
		runShared(t, want, []iterable{a, b}, []func() Next{setIter(a), setIter(b)})
	})
}

type setSnapshot struct {
	rdate, exdate []time.Time
	recurrence    []string
	str           string
}

func snapshotSet(set *Set) setSnapshot {
	return setSnapshot{
		rdate:      append([]time.Time(nil), set.GetRDate()...),
		exdate:     append([]time.Time(nil), set.GetExDate()...),
		recurrence: append([]string(nil), set.Recurrence()...),
		str:        set.String(),
	}
}

func TestIterationKeepsSetOrder(t *testing.T) {
	for _, tt := range []struct {
		name    string
		iterate func(*Set)
	}{
		{"All", func(s *Set) { s.All() }},
		{"Between", func(s *Set) { s.Between(concDate(3), concDate(25), true) }},
		{"Iterator, two values", func(s *Set) {
			next := s.Iterator()
			next()
			next()
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			set := newConcSet(t)
			before := snapshotSet(set)
			if before.rdate[0].Day() != 29 {
				t.Fatalf("fixture must start unsorted: %v", before.rdate)
			}
			tt.iterate(set)
			if after := snapshotSet(set); !reflect.DeepEqual(after, before) {
				t.Errorf("iteration changed the set:\nbefore %+v\nafter  %+v", before, after)
			}
		})
	}
}

func TestIterationKeepsRRuleState(t *testing.T) {
	r := newConcRule(t)
	str, orig, opts := r.String(), r.OrigOptions, r.Options
	if got := r.All(); len(got) != 20 {
		t.Fatalf("got %d occurrences, want 20", len(got))
	}
	if r.String() != str || !reflect.DeepEqual(r.OrigOptions, orig) || !reflect.DeepEqual(r.Options, opts) {
		t.Error("iterating to COUNT changed the rule's exported state")
	}
}
