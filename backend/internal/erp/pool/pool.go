// Package pool runs independent jobs with bounded concurrency.
package pool

import (
	"context"
	"fmt"
	"sync"
)

const (
	MinWorkers = 5
	MaxWorkers = 10
)

// Result pairs a job with its outcome. One failure does not stop the others:
// the caller reconciles successful lots and retries the failed ones.
type Result[J, R any] struct {
	Job   J
	Value R
	Err   error
}

// Run calls fn for every job on at most workers goroutines (clamped to
// MinWorkers..MaxWorkers) and returns results in job order. After ctx is
// cancelled, jobs not yet started report ctx.Err().
func Run[J, R any](ctx context.Context, workers int, jobs []J, fn func(context.Context, J) (R, error)) []Result[J, R] {
	workers = min(max(workers, MinWorkers), MaxWorkers)
	results := make([]Result[J, R], len(jobs))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(jobs)) {
		wg.Go(func() {
			for i := range next {
				results[i] = call(ctx, jobs[i], fn)
			}
		})
	}
	for i := range jobs {
		next <- i // workers drain quickly once ctx is cancelled
	}
	close(next)
	wg.Wait()
	return results
}

// call turns a panic in one job into that job's error.
func call[J, R any](ctx context.Context, job J, fn func(context.Context, J) (R, error)) (res Result[J, R]) {
	res.Job = job
	defer func() {
		if p := recover(); p != nil {
			res.Err = fmt.Errorf("job panicked: %v", p)
		}
	}()
	if res.Err = ctx.Err(); res.Err != nil {
		return res
	}
	res.Value, res.Err = fn(ctx, job)
	return res
}
