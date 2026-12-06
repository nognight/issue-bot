package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"issuebot.local/app/internal/config"
	"issuebot.local/app/internal/sqlite"
	"issuebot.local/app/internal/webhook"
	"issuebot.local/core"
	"issuebot.local/github"
)

func main() {
	demo := flag.Bool("demo", false, "run with local preview output and no GitHub API calls")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *demo); err != nil {
		slog.Error("issue bot stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, demo bool) error {
	cfg, err := config.Load(demo)
	if err != nil {
		return err
	}
	mode := "github"
	var api core.Provider = github.NewClient(cfg.Token)
	if demo {
		mode = "demo"
		api = demoProvider{}
	}

	store, err := sqlite.Open(ctx, cfg.Database, mode)
	if err != nil {
		return err
	}
	defer store.Close()

	logger := slog.Default()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("POST /webhooks/github/local", webhook.Handler{
		Secret: cfg.Secret, Repositories: cfg.Repositories, BotLogin: cfg.BotLogin, Queue: store, Logger: logger,
	})
	server := &http.Server{
		Addr: cfg.Listen, Handler: mux,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second,
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return err
	}
	workerCtx, cancelWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	worker := core.Worker{
		Queue: store,
		Provider: allowedProvider{
			Provider: api, repositories: cfg.Repositories, botLogin: cfg.BotLogin,
		},
		Runtime: core.PreviewRuntime{},
		Logger:  logger,
	}
	go func() {
		defer close(workerDone)
		worker.Run(workerCtx)
	}()
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	logger.Info("issue bot listening", "address", listener.Addr().String(), "mode", mode)

	select {
	case err = <-serverDone:
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = server.Shutdown(shutdownCtx)
		cancel()
		if err != nil {
			server.Close()
		}
	}
	cancelWorker()
	<-workerDone
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type allowedProvider struct {
	core.Provider
	repositories map[int64]struct{}
	botLogin     string
}

func (p allowedProvider) CanRequest(ctx context.Context, req core.Request) (bool, error) {
	if _, ok := p.repositories[req.RepositoryID]; !ok || github.IsBotAccount(req.Actor, p.botLogin) {
		return false, nil
	}
	return p.Provider.CanRequest(ctx, req)
}

type demoProvider struct{}

func (demoProvider) CanRequest(context.Context, core.Request) (bool, error) { return true, nil }

func (demoProvider) Publish(ctx context.Context, task core.Task, output string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := fmt.Printf("Task %d for %s #%d\n%s\n", task.ID, task.Repository, task.Number, output)
	return err
}
