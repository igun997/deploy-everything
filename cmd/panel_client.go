package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// panelClient talks directly to Easypanel tRPC (POST-only, flat JSON response)
type panelClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func newPanelClient() *panelClient {
	timeout := 5 * time.Minute
	if raw := os.Getenv("EASYPANEL_HTTP_TIMEOUT"); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			timeout = parsed
		}
	}
	return &panelClient{
		baseURL: getEndpoint(),
		token:   getAPIKey(),
		httpClient: &http.Client{
			// deployService blocks while images pull/start; 30s was too short.
			Timeout: timeout,
		},
	}
}

// TRPCResponse is the flat response: {"json": T, "meta": ...}
type TRPCResponse[T any] struct {
	JSON T   `json:"json"`
	Meta any `json:"meta,omitempty"`
}

// TRPCError represents an error from tRPC
type TRPCError struct {
	Defined bool   `json:"defined"`
	Code    string `json:"code"`
	Status  int    `json:"status"`
	Message string `json:"message"`
}

func (e *TRPCError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (c *panelClient) call(ctx context.Context, route string, input any, result any) error {
	body := map[string]any{"json": input}
	buf, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+route, bytes.NewReader(buf))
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

	// Check for error response
	if resp.StatusCode >= 400 {
		var trpcErr TRPCError
		if json.Unmarshal(respBody, &trpcErr) == nil && trpcErr.Message != "" {
			return &trpcErr
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	// Check if response body itself is an error
	var maybeErr struct {
		JSON *TRPCError `json:"json"`
	}
	if json.Unmarshal(respBody, &maybeErr) == nil && maybeErr.JSON != nil && maybeErr.JSON.Code != "" {
		return maybeErr.JSON
	}

	if result != nil {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("decode: %w (body: %s)", err, string(respBody))
		}
	}

	return nil
}
