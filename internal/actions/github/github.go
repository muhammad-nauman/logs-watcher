package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"logs-watcher/internal/config"
)

type Client struct {
	Cfg config.GitHubConfig
}

func (c Client) CreateIssue(ctx context.Context, title, body string, labels []string) error {
	owner, repo, err := splitRepo(c.Cfg.Repo)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"title":  title,
		"body":   body,
		"labels": labels,
	}
	b, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues", owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	setHeaders(req, c.Cfg.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("github issue create failed: %s", strings.TrimSpace(string(bodyBytes)))
	}
	return nil
}

func (c Client) IssueExists(ctx context.Context, fingerprint string) (bool, error) {
	owner, repo, err := splitRepo(c.Cfg.Repo)
	if err != nil {
		return false, err
	}
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues?state=open&per_page=100", owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	setHeaders(req, c.Cfg.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return false, fmt.Errorf("github list issues failed: %s", strings.TrimSpace(string(bodyBytes)))
	}
	var issues []struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&issues); err != nil {
		return false, err
	}
	for _, it := range issues {
		if strings.Contains(it.Body, "Fingerprint: "+fingerprint) {
			return true, nil
		}
	}
	return false, nil
}

func splitRepo(repo string) (string, string, error) {
	parts := strings.Split(repo, "/")
	if len(parts) != 2 {
		return "", "", errors.New("github repo must be in the form owner/repo")
	}
	return parts[0], parts[1], nil
}

func setHeaders(req *http.Request, token string) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "logs-watcher")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("X-GitHub-Api-Version", time.Now().Format("2006-01-02"))
}
