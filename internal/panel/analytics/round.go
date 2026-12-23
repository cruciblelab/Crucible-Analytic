package analytics

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/resources"
)

// callsAtOnce is how many of a page's calls are in flight together: as
// many as the read API has connections, by the rule the API sizes its
// pool with. A call beyond that would only wait in the API's queue
// instead of this one - and there it waits in no particular order, while
// here the cards go first. On a deployment that gave the API another
// size, or another machine, the number is a guess and the page still
// works; the budget below is what bounds it.
func callsAtOnce() int { return int(resources.DefaultPoolMaxConns()) }

// answeredKey carries a round's "the API has answered something" flag to
// get, which is the one place that sees answers.
type answeredKey struct{}

// round makes a page's calls, in order, callsAtOnce at a time, inside
// one PageTimeout.
//
// # Why a call has no limit of its own
//
// It had one, five seconds, and it was counted from the moment the page
// was asked for. A full page is fourteen calls to an API with four
// connections, so most of that time was spent waiting for a turn:
// measured on a month of 3,6 million rows, where no call takes longer
// than about three seconds by itself, the page lost up to nine blocks -
// the cards first, because the summary asks several questions and queues
// again for each. The reader waits for the page, so the page is what has
// a limit.
//
// # Why there is still a shorter one
//
// Because an API that is down should be reported sooner than one that is
// busy. Nothing at all having answered after RequestTimeout is what
// tells them apart, and it ends the round there. A refused connection
// needs neither limit: every call fails at once.
func (c *Client) round(ctx context.Context, calls ...func(context.Context)) {
	ctx, cancel := context.WithTimeout(ctx, PageTimeout)
	defer cancel()

	var answered atomic.Bool
	ctx, giveUp := context.WithCancelCause(context.WithValue(ctx, answeredKey{}, &answered))
	defer giveUp(nil)
	silence := time.AfterFunc(RequestTimeout, func() {
		if !answered.Load() {
			giveUp(fmt.Errorf("it answered nothing in %v", RequestTimeout))
		}
	})
	defer silence.Stop()

	next := make(chan func(context.Context))
	var wg sync.WaitGroup
	for range min(callsAtOnce(), len(calls)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for call := range next {
				call(ctx)
			}
		}()
	}
	for _, call := range calls {
		// A round that has ended still hands out what is left: each call
		// then fails at once, which is how its block learns it has no
		// numbers.
		next <- call
	}
	close(next)
	wg.Wait()
}

// markAnswered records that the API said something - an error status
// included, since a service that refuses is not one that is down.
func markAnswered(ctx context.Context) {
	if answered, ok := ctx.Value(answeredKey{}).(*atomic.Bool); ok {
		answered.Store(true)
	}
}
