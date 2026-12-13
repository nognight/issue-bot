package core

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Command string

const (
	Plan    Command = "plan"
	Analyze Command = "analyze"
)

type Request struct {
	DeliveryID   string
	RepositoryID int64
	Repository   string
	Number       int
	PullRequest  bool
	CommentID    int64
	ActorID      int64
	Actor        string
	Command      Command
}

type Task struct {
	ID int64
	Request
}

type State string

const (
	Succeeded     State = "succeeded"
	Failed        State = "failed"
	Indeterminate State = "indeterminate"
)

type Queue interface {
	Enqueue(context.Context, Request) (inserted bool, err error)
	Claim(context.Context, time.Duration) (*Task, error)
	Finish(context.Context, int64, State) error
}

type Provider interface {
	CanRequest(context.Context, Request) (bool, error)
	Publish(context.Context, Task, string) error
}

type Runtime interface {
	Run(context.Context, Task) (string, error)
}

func ParseCommand(body, mention string) (Command, bool) {
	line := body
	if end := strings.IndexAny(body, "\r\n"); end >= 0 {
		line = body[:end]
	}
	// Tabs and four initial spaces can start Markdown code blocks.
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) >= 4 {
		return "", false
	}
	line = trimmed
	words := strings.Fields(line)
	if strings.HasPrefix(line, "\t") || len(words) < 2 || !strings.EqualFold(words[0], mention) {
		return "", false
	}
	switch command := Command(strings.ToLower(words[1])); command {
	case Plan, Analyze:
		return command, true
	default:
		return "", false
	}
}

// PreviewRuntime generates deterministic, read-only responses for the local MVP.
type PreviewRuntime struct{}

func (PreviewRuntime) Run(ctx context.Context, task Task) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	target := "issue"
	if task.PullRequest {
		target = "pull request"
	}
	heading := fmt.Sprintf("### %s preview for %s #%d\n\n", task.Command, target, task.Number)
	switch task.Command {
	case Plan:
		return heading + "1. Confirm the expected behavior and acceptance criteria in this thread.\n" +
			"2. Identify the affected code and the smallest change that addresses the request.\n" +
			"3. Reproduce the behavior, then verify the change with targeted tests.", nil
	case Analyze:
		return heading + "The command came from a new comment. " +
			"Use the thread to collect reproduction steps, expected behavior, and relevant test output. " +
			"This preview has no repository checkout.", nil
	default:
		return "", fmt.Errorf("unsupported command %q", task.Command)
	}
}
