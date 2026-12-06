package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"issuebot.local/core"
)

var (
	ErrSignature = errors.New("invalid GitHub webhook signature")
	ErrPayload   = errors.New("invalid GitHub webhook payload")
	ownerPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)
	repoPattern  = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,100}$`)
)

type account struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Type  string `json:"type"`
}

type commentEvent struct {
	Action     string `json:"action"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	Issue struct {
		Number      int             `json:"number"`
		PullRequest json.RawMessage `json:"pull_request"`
	} `json:"issue"`
	Comment struct {
		ID                int64   `json:"id"`
		Body              string  `json:"body"`
		User              account `json:"user"`
		AuthorAssociation string  `json:"author_association"`
	} `json:"comment"`
	Sender account `json:"sender"`
}

func ValidRepository(name string) bool {
	owner, repo, ok := strings.Cut(name, "/")
	return ok && ownerPattern.MatchString(owner) && repoPattern.MatchString(repo) && repo != "." && repo != ".."
}

// Decode validates the raw delivery before inspecting its headers or JSON.
func Decode(headers http.Header, body, secret []byte, mention string) (*core.Request, error) {
	signature, ok := strings.CutPrefix(headers.Get("X-Hub-Signature-256"), "sha256=")
	provided, err := hex.DecodeString(signature)
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	if len(secret) == 0 || !ok || err != nil || !hmac.Equal(mac.Sum(nil), provided) {
		return nil, ErrSignature
	}
	if headers.Get("X-GitHub-Event") != "issue_comment" {
		return nil, nil
	}
	var event commentEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, ErrPayload
	}
	if event.Action != "created" || event.Sender.Type != "User" || event.Comment.User.Type != "User" {
		return nil, nil
	}
	switch event.Comment.AuthorAssociation {
	case "OWNER", "MEMBER", "COLLABORATOR":
	default:
		return nil, nil
	}
	command, ok := core.ParseCommand(event.Comment.Body, mention)
	if !ok {
		return nil, nil
	}
	deliveryID := headers.Get("X-GitHub-Delivery")
	if len(deliveryID) == 0 || len(deliveryID) > 128 ||
		event.Repository.ID <= 0 || !ValidRepository(event.Repository.FullName) ||
		event.Issue.Number <= 0 || event.Comment.ID <= 0 || event.Sender.ID <= 0 ||
		event.Sender.ID != event.Comment.User.ID || !ownerPattern.MatchString(event.Sender.Login) {
		return nil, ErrPayload
	}
	pr := len(event.Issue.PullRequest) > 0 && string(event.Issue.PullRequest) != "null"
	return &core.Request{
		DeliveryID: deliveryID, RepositoryID: event.Repository.ID, Repository: event.Repository.FullName,
		Number: event.Issue.Number, PullRequest: pr, CommentID: event.Comment.ID,
		ActorID: event.Sender.ID, Actor: event.Sender.Login, Command: command,
	}, nil
}
