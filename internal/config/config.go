package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Listen       string
	Database     string
	Secret       []byte
	Repositories map[int64]struct{}
	Token        string
	BotLogin     string
}

func Load(demo bool) (Config, error) {
	cfg := Config{
		Listen:       valueOr("ISSUEBOT_LISTEN", "127.0.0.1:8080"),
		Database:     valueOr("ISSUEBOT_DB", "issuebot.db"),
		Secret:       []byte(os.Getenv("GITHUB_WEBHOOK_SECRET")),
		Repositories: make(map[int64]struct{}),
		Token:        strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		BotLogin:     strings.TrimSpace(os.Getenv("GITHUB_BOT_LOGIN")),
	}
	if demo {
		cfg.Database = valueOr("ISSUEBOT_DB", "issuebot-demo.db")
	}
	if len(cfg.Secret) == 0 {
		return Config{}, errors.New("GITHUB_WEBHOOK_SECRET is required")
	}
	for _, text := range strings.Split(os.Getenv("ISSUEBOT_REPOSITORY_IDS"), ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil || id <= 0 {
			return Config{}, fmt.Errorf("ISSUEBOT_REPOSITORY_IDS must contain comma-separated positive GitHub repository IDs")
		}
		cfg.Repositories[id] = struct{}{}
	}
	if !demo && (cfg.Token == "" || cfg.BotLogin == "") {
		return Config{}, errors.New("GITHUB_TOKEN and GITHUB_BOT_LOGIN are required outside demo mode")
	}
	return cfg, nil
}

func valueOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
