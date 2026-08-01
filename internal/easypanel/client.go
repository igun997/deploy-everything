package easypanel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client wraps Easypanel tRPC calls
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// NewClient creates Easypanel tRPC client
func NewClient(endpoint, token string) *Client {
	return &Client{
		baseURL: endpoint,
		token:   token,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// Response is the flat tRPC response envelope
type Response[T any] struct {
	JSON T   `json:"json"`
	Meta any `json:"meta,omitempty"`
}

// APIError from tRPC
type APIError struct {
	Code    string `json:"code"`
	Status  int    `json:"status"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Call executes a tRPC POST request
func (c *Client) Call(ctx context.Context, route string, input any, result any) error {
	body := map[string]any{"json": input}
	buf, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/trpc/"+route, bytes.NewReader(buf))
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	if resp.StatusCode >= 400 {
		var apiErr APIError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Message != "" {
			return &apiErr
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	// Check inline error
	var maybeErr struct {
		JSON *APIError `json:"json"`
	}
	if json.Unmarshal(respBody, &maybeErr) == nil && maybeErr.JSON != nil && maybeErr.JSON.Code != "" {
		return maybeErr.JSON
	}

	if result != nil {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
	}

	return nil
}
