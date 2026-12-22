package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const DefaultEndpoint = "https://wrexer.com/api"

// ErrNotFound is returned when an API resource returns HTTP 404 or is soft-deleted.
var ErrNotFound = errors.New("resource not found")

// APIError captures non-2xx HTTP responses from the Wrexer control-plane API.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("wrexer API error (HTTP %d): %s", e.StatusCode, e.Message)
}

// IsNotFound reports whether err represents a missing or deleted resource.
func IsNotFound(err error) bool {
	if errors.Is(err, ErrNotFound) {
		return true
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// Client is a lightweight REST client for the Wrexer user API.
type Client struct {
	Endpoint   string
	APIKey     string
	HTTPClient *http.Client
}

// CLIConfig mirrors ~/.wrexer/config.json created by `wrexer login`.
type CLIConfig struct {
	APIKey string `json:"apiKey"`
	APIURL string `json:"apiUrl"`
}

// LoadCLIConfig reads ~/.wrexer/config.json if present. Missing files are ignored.
func LoadCLIConfig() CLIConfig {
	home, err := os.UserHomeDir()
	if err != nil {
		return CLIConfig{}
	}
	raw, err := os.ReadFile(filepath.Join(home, ".wrexer", "config.json"))
	if err != nil {
		return CLIConfig{}
	}
	var cfg CLIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return CLIConfig{}
	}
	return cfg
}

// New constructs a Wrexer API client.
func New(endpoint, apiKey string) *Client {
	ep := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if ep == "" {
		ep = DefaultEndpoint
	}
	return &Client{
		Endpoint: ep,
		APIKey:   strings.TrimSpace(apiKey),
		HTTPClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// Do performs an authenticated JSON HTTP request against the Wrexer API.
func (c *Client) Do(ctx context.Context, method, path string, reqBody, respBody any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	url := c.Endpoint + "/" + strings.TrimLeft(path, "/")
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "terraform-provider-wrexer")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s %s failed: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response %s %s: %w", method, path, err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return &APIError{StatusCode: http.StatusNotFound, Message: extractErrorMessage(raw, "not found")}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{StatusCode: resp.StatusCode, Message: extractErrorMessage(raw, http.StatusText(resp.StatusCode))}
	}

	if respBody != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, respBody); err != nil {
			return fmt.Errorf("decode response %s %s: %w (body: %s)", method, path, err, truncate(string(raw), 240))
		}
	}
	return nil
}

func extractErrorMessage(raw []byte, fallback string) string {
	var parsed struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if parsed.Error != "" {
			return parsed.Error
		}
		if parsed.Message != "" {
			return parsed.Message
		}
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" {
		return truncate(trimmed, 240)
	}
	return fallback
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// Poll repeatedly invokes fn until it returns (true, nil), returns a non-nil error,
// or the context/timeout expires.
func Poll(ctx context.Context, interval, timeout time.Duration, fn func(context.Context) (bool, error)) error {
	pollCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		done, err := fn(pollCtx)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
		select {
		case <-pollCtx.Done():
			return fmt.Errorf("timed out waiting for resource state: %w", pollCtx.Err())
		case <-time.After(interval):
		}
	}
}
