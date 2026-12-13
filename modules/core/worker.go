package core

import (
	"context"
	"log/slog"
	"time"
)

type Worker struct {
	Queue    Queue
	Provider Provider
	Runtime  Runtime
	Logger   *slog.Logger
}

const (
	taskTimeout = 30 * time.Second
	lease       = 2 * time.Minute
)

func (w Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		task, err := w.Queue.Claim(ctx, lease)
		if err != nil {
			w.Logger.Error("claim task", "error", err)
		}
		if task != nil {
			// Stop claiming on shutdown, but let the current task finish within taskTimeout.
			w.process(context.WithoutCancel(ctx), *task)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w Worker) process(ctx context.Context, task Task) {
	runCtx, cancel := context.WithTimeout(ctx, taskTimeout)
	defer cancel()
	state := Failed
	allowed, err := w.Provider.CanRequest(runCtx, task.Request)
	if err == nil && allowed {
		var output string
		output, err = w.Runtime.Run(runCtx, task)
		if err == nil {
			state = Indeterminate
			err = w.Provider.Publish(runCtx, task, output)
			if err == nil {
				state = Succeeded
			}
		}
	}
	if err != nil {
		w.Logger.Warn("task processing error", "task_id", task.ID, "error", err)
	}
	// Record the outcome even if the task timed out.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	if err := w.Queue.Finish(finishCtx, task.ID, state); err != nil {
		w.Logger.Error("record task outcome", "task_id", task.ID, "error", err)
		return
	}
	w.Logger.Info("task completed", "task_id", task.ID, "state", state)
}
