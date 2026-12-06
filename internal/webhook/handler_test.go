package webhook_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"issuebot.local/app/internal/sqlite"
	"issuebot.local/app/internal/webhook"
	"issuebot.local/core"
)

func TestSignedDeliveryPersistsOneTask(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	store, err := sqlite.Open(ctx, dbPath, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	body, err := os.ReadFile("../../tests/fixtures/webhooks/github-issue-comment.json")
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("demo-secret")
	handler := webhook.Handler{
		Secret: secret, Repositories: map[int64]struct{}{123: {}}, Queue: store, Logger: slog.Default(),
	}
	send := func(payload []byte, delivery string, key []byte, want int) {
		t.Helper()
		mac := hmac.New(sha256.New, key)
		mac.Write(payload)
		req := httptest.NewRequest(http.MethodPost, "/webhooks/github/local", bytes.NewReader(payload))
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		req.Header.Set("X-GitHub-Event", "issue_comment")
		req.Header.Set("X-GitHub-Delivery", delivery)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("delivery %s = HTTP %d, want %d", delivery, res.Code, want)
		}
	}
	send(body, "forged", []byte("wrong"), http.StatusUnauthorized)
	send(bytes.Replace(body, []byte("123"), []byte("999"), 1), "other-repo", secret, http.StatusNoContent)
	send(body, "first", secret, http.StatusAccepted)
	send(body, "first", secret, http.StatusNoContent)
	send(body, "redelivered", secret, http.StatusNoContent)

	other, err := sqlite.Open(ctx, dbPath, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	task, err := other.Claim(ctx, time.Minute)
	if err != nil || task == nil || task.Command != core.Plan || task.Number != 42 {
		t.Fatalf("claim = %+v, %v", task, err)
	}
	if extra, err := store.Claim(ctx, time.Minute); extra != nil || err != nil {
		t.Fatalf("extra task = %+v, %v", extra, err)
	}
	if err := other.Finish(ctx, task.ID, core.Succeeded); err != nil {
		t.Fatal(err)
	}
	if live, err := sqlite.Open(ctx, dbPath, "github"); err == nil {
		live.Close()
		t.Fatal("live mode opened a demo database")
	}
}
