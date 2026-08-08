package easypanel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// Client wraps Easypanel tRPC calls
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	versionState
}

// defaultTimeout covers the panel's synchronous deploy calls. deployService
// blocks until the stack is pulled and started, which is seconds for a small
// image but minutes for a multi-service compose stack.
const defaultTimeout = 5 * time.Minute

// NewClient creates Easypanel tRPC client. Timeout can be overridden with
// EASYPANEL_HTTP_TIMEOUT (any Go duration, e.g. "90s", "10m").
func NewClient(endpoint, token string) *Client {
	return &Client{
		baseURL: endpoint,
		token:   token,
		httpClient: &http.Client{
			Timeout: timeoutFromEnv(),
		},
	}
}

func timeoutFromEnv() time.Duration {
	raw := os.Getenv("EASYPANEL_HTTP_TIMEOUT")
	if raw == "" {
		return defaultTimeout
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return defaultTimeout
	}
	return d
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
	// FieldErrors holds the panel's zod validation errors keyed by input field.
	FieldErrors map[string]string `json:"-"`
}

func (e *APIError) Error() string {
	if len(e.FieldErrors) > 0 {
		fields := make([]string, 0, len(e.FieldErrors))
		for k, v := range e.FieldErrors {
			fields = append(fields, k+": "+v)
		}
		sort.Strings(fields)
		return fmt.Sprintf("[%s] %s (%s)", e.Code, e.Message, strings.Join(fields, ", "))
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// logStoreFailureMarkers are the messages the panel surfaces when its own
// fetch to Loki fails. The panel wraps them all as BAD_REQUEST, so the message
// is the only signal.
var logStoreFailureMarkers = []string{
	"fetch failed", // undici could not connect or resolve easypanel-loki
	"loki http",    // Loki answered with a non-2xx status
	"loki query",   // Loki answered with status != success
	"econnrefused", // surfaced by some Node builds
	"enotfound",    // DNS failure for the Loki service name
	"eai_again",    // transient DNS failure
}

// IsLogStoreUnreachable reports whether err describes the panel failing to
// reach its Loki log store rather than a bad request from this client.
func IsLogStoreUnreachable(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	msg := strings.ToLower(apiErr.Message)
	for _, marker := range logStoreFailureMarkers {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// IsNotFound reports whether err is the panel's NOT_FOUND. The panel returns it
// both for a missing service and for a service of a different type than the
// route's namespace, since each type only inspects its own services.
func IsNotFound(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.Code == "NOT_FOUND" || apiErr.Status == 404
}

// trpcErrorEnvelope is how the panel reports errors: nested under "json", with
// zod field errors under data.zodErrors.
type trpcErrorEnvelope struct {
	JSON *struct {
		Code    string `json:"code"`
		Status  int    `json:"status"`
		Message string `json:"message"`
		Data    struct {
			ZodErrors map[string]string `json:"zodErrors"`
		} `json:"data"`
	} `json:"json"`
}

// parseAPIError extracts a panel error from a response body, returning nil when
// the body does not describe an error.
func parseAPIError(body []byte) *APIError {
	var env trpcErrorEnvelope
	if err := json.Unmarshal(body, &env); err == nil && env.JSON != nil && (env.JSON.Code != "" || env.JSON.Message != "") {
		return &APIError{
			Code:        env.JSON.Code,
			Status:      env.JSON.Status,
			Message:     env.JSON.Message,
			FieldErrors: env.JSON.Data.ZodErrors,
		}
	}
	// Some panel responses (and proxies) return a flat error object.
	var flat APIError
	if err := json.Unmarshal(body, &flat); err == nil && flat.Message != "" {
		return &flat
	}
	return nil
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
		if apiErr := parseAPIError(respBody); apiErr != nil {
			return apiErr
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	// A 200 response can still carry an inline error envelope.
	if apiErr := parseAPIError(respBody); apiErr != nil && apiErr.Code != "" {
		return apiErr
	}

	if result != nil {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
	}

	return nil
}
