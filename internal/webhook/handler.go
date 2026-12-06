package webhook

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"issuebot.local/core"
	"issuebot.local/github"
)

const maxBody = 2 << 20

type Handler struct {
	Secret       []byte
	Repositories map[int64]struct{}
	BotLogin     string
	Queue        core.Queue
	Logger       *slog.Logger
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "could not read body", http.StatusBadRequest)
		}
		return
	}

	req, err := github.Decode(r.Header, body, h.Secret, "@ai-bot")
	switch {
	case errors.Is(err, github.ErrSignature):
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	case err != nil:
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	case req == nil || github.IsBotAccount(req.Actor, h.BotLogin):
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := h.Repositories[req.RepositoryID]; !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	inserted, err := h.Queue.Enqueue(r.Context(), *req)
	if err != nil {
		h.Logger.Error("persist GitHub task", "error", err)
		http.Error(w, "could not store delivery", http.StatusServiceUnavailable)
		return
	}
	if !inserted {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
