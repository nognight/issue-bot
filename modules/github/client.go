package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"issuebot.local/core"
)

type Client struct {
	token string
	http  *http.Client
}

func NewClient(token string) *Client {
	return &Client{token: token, http: &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (c *Client) CanRequest(ctx context.Context, req core.Request) (bool, error) {
	if !ValidRepository(req.Repository) || !ownerPattern.MatchString(req.Actor) {
		return false, errors.New("invalid GitHub task identity")
	}
	var repo struct {
		ID int64 `json:"id"`
	}
	status, err := c.request(ctx, http.MethodGet, "/repos/"+req.Repository, nil, &repo)
	if err != nil || status == http.StatusNotFound || repo.ID != req.RepositoryID {
		return false, err
	}

	var response struct {
		Permission string  `json:"permission"`
		User       account `json:"user"`
	}
	path := "/repos/" + req.Repository + "/collaborators/" + req.Actor + "/permission"
	status, err = c.request(ctx, http.MethodGet, path, nil, &response)
	if err != nil || status == http.StatusNotFound {
		return false, err
	}
	return response.User.ID == req.ActorID &&
		(response.Permission == "write" || response.Permission == "admin"), nil
}

func (c *Client) Publish(ctx context.Context, task core.Task, output string) error {
	if !ValidRepository(task.Repository) || task.Number <= 0 {
		return errors.New("invalid GitHub target")
	}
	body := struct {
		Body string `json:"body"`
	}{fmt.Sprintf("<!-- issuebot-task:%d -->\n%s", task.ID, output)}
	path := "/repos/" + task.Repository + "/issues/" + strconv.Itoa(task.Number) + "/comments"
	status, err := c.request(ctx, http.MethodPost, path, body, nil)
	if err == nil && status != http.StatusCreated {
		return fmt.Errorf("GitHub comment returned HTTP %d", status)
	}
	return err
}

func (c *Client) request(ctx context.Context, method, path string, body, result any) (int, error) {
	var data io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		data = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, data)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return res.StatusCode, nil
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("GitHub %s returned HTTP %d", method, res.StatusCode)
	}
	if result != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(result); err != nil {
			return res.StatusCode, fmt.Errorf("decode GitHub response: %w", err)
		}
	}
	return res.StatusCode, nil
}

// IsBotAccount also excludes the configured service account when it uses a user token.
func IsBotAccount(actor, botLogin string) bool {
	return botLogin != "" && strings.EqualFold(actor, botLogin)
}
