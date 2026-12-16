package rrule

import (
	"context"
	"time"
)

// nestedIterator is the rule's iterator inside a Set's IteratorContext: it
// shares the Set's stop signal and leaves the check before each value to the
// Set.
func (r *RRule) nestedIterator(sig *stopSignal) Next {
	if r.empty {
		return emptyNext
	}
	iterator := r.newIteratorSignal(sig)
	iterator.nested = true
	if sig.stopped {
		iterator.halt()
		return emptyNext
	}
	return iterator.nextContext
}

// BetweenContext returns the occurrences between after and before, as Between does, stopping when
// ctx is done. If it stops, it returns ctx.Err(), and the occurrences returned with it are not a
// complete answer. Growing the result slice is not interrupted, so a very large window can take
// longer to stop; iterate with IteratorContext to bound that too. ctx must not be nil.
func (r *RRule) BetweenContext(ctx context.Context, after, before time.Time, inc bool) ([]time.Time, error) {
	next, err := r.IteratorContext(ctx)
	return between(next, after, before, inc), err()
}

// BetweenContext returns the set's occurrences between after and before, as Between does,
// stopping when ctx is done, as RRule.BetweenContext does.
func (set *Set) BetweenContext(ctx context.Context, after, before time.Time, inc bool) ([]time.Time, error) {
	next, err := set.IteratorContext(ctx)
	return between(next, after, before, inc), err()
}
