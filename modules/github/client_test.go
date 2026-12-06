package github

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"issuebot.local/core"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestAuthorizeAndPublish(t *testing.T) {
	client := NewClient("test-token")
	permission := "write"
	posts := 0
	client.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatalf("unexpected GitHub request to %s", r.URL)
		}
		var body string
		status := http.StatusOK
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/example/demo":
			body = `{"id":123}`
		case "GET /repos/example/demo/collaborators/developer/permission":
			body = `{"user":{"id":789},"permission":"` + permission + `"}`
		case "POST /repos/example/demo/issues/42/comments":
			var comment struct{ Body string }
			if err := json.NewDecoder(r.Body).Decode(&comment); err != nil {
				t.Fatal(err)
			}
			if comment.Body != "<!-- issuebot-task:1 -->\npreview" {
				t.Fatalf("unexpected comment %q", comment.Body)
			}
			posts++
			status = http.StatusCreated
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	req := core.Request{Repository: "example/demo", RepositoryID: 123, Number: 42, ActorID: 789, Actor: "developer"}
	if allowed, err := client.CanRequest(t.Context(), req); !allowed || err != nil {
		t.Fatalf("expected write access, got %t, %v", allowed, err)
	}
	if err := client.Publish(t.Context(), core.Task{ID: 1, Request: req}, "preview"); err != nil || posts != 1 {
		t.Fatalf("publish count = %d, error = %v", posts, err)
	}
	permission = "read"
	if allowed, err := client.CanRequest(t.Context(), req); allowed || err != nil {
		t.Fatalf("expected read-only user to be denied, got %t, %v", allowed, err)
	}
	req.RepositoryID++
	if allowed, err := client.CanRequest(t.Context(), req); allowed || err != nil {
		t.Fatalf("expected repository mismatch to be denied, got %t, %v", allowed, err)
	}
}
