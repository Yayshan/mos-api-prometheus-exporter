package mosapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Yayshan/mos-api-prometheus-exporter/internal/config"
)

type Client struct {
	baseURL string
	http    *http.Client
	auth    config.AuthConfig
}

func New(cfg config.Config) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: cfg.TLS.InsecureSkipVerify}

	return &Client{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		http: &http.Client{
			Timeout:   cfg.HTTPTimeout,
			Transport: transport,
		},
		auth: cfg.Auth,
	}
}

func (c *Client) Fetch(ctx context.Context, target config.Target) (any, error) {
	req, err := http.NewRequestWithContext(ctx, target.Method, c.baseURL+target.Path, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	if c.auth.Type != "" {
		switch strings.ToLower(c.auth.Type) {
		case "bearer":
			req.Header.Set(c.auth.Header, "Bearer "+c.auth.Token)
		case "header":
			req.Header.Set(c.auth.Header, c.auth.Token)
		case "basic":
			req.SetBasicAuth(c.auth.User, c.auth.Pass)
		}
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	var payload any
	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return payload, nil
}

func WithTimeout(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, timeout)
}
