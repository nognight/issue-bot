package core

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

type shutdownQueue struct {
	Queue
	t       *testing.T
	claimed bool
	state   State
}

func (q *shutdownQueue) Claim(context.Context, time.Duration) (*Task, error) {
	if q.claimed {
		q.t.Fatal("claimed another task after shutdown")
	}
	q.claimed = true
	return &Task{ID: 1, Request: Request{Command: Plan}}, nil
}

func (q *shutdownQueue) Finish(ctx context.Context, id int64, state State) error {
	if id != 1 || ctx.Err() != nil {
		q.t.Fatalf("finish task %d: %v", id, ctx.Err())
	}
	q.state = state
	return nil
}

type shutdownProvider struct {
	stop  context.CancelFunc
	posts int
}

func (p *shutdownProvider) CanRequest(ctx context.Context, _ Request) (bool, error) {
	p.stop()
	return true, ctx.Err()
}

func (p *shutdownProvider) Publish(ctx context.Context, _ Task, _ string) error {
	p.posts++
	return ctx.Err()
}

func TestShutdownDrainsClaimedTask(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	queue := &shutdownQueue{t: t}
	provider := &shutdownProvider{stop: stop}
	worker := Worker{Queue: queue, Provider: provider, Runtime: PreviewRuntime{}, Logger: slog.Default()}
	worker.Run(ctx)
	if queue.state != Succeeded || provider.posts != 1 {
		t.Fatalf("state = %q, posts = %d", queue.state, provider.posts)
	}
}
