package easypanel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallSurfacesZodFieldErrors(t *testing.T) {
	// The panel rejects bad input with 400 and nests the reason under
	// json.data.zodErrors. That detail is the whole diagnosis, so it has to
	// reach the caller.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"json":{"code":"BAD_REQUEST","status":400,"message":"Input validation failed","data":{"zodErrors":{"content":"Required","rootPath":"Required"}}}}`))
	}))
	defer srv.Close()

	err := NewClient(srv.URL, "token").Call(context.Background(), "services.compose.updateSourceInline", map[string]any{}, nil)
	if err == nil {
		t.Fatal("want error, got nil")
	}

	var apiErr *APIError
	if !asAPIError(err, &apiErr) {
		t.Fatalf("want *APIError, got %T: %v", err, err)
	}
	if apiErr.Code != "BAD_REQUEST" || apiErr.Status != 400 {
		t.Errorf("want BAD_REQUEST/400, got %s/%d", apiErr.Code, apiErr.Status)
	}
	if apiErr.FieldErrors["content"] != "Required" {
		t.Errorf("want content field error, got %v", apiErr.FieldErrors)
	}

	msg := err.Error()
	for _, want := range []string{"Input validation failed", "content: Required", "rootPath: Required"} {
		if !strings.Contains(msg, want) {
			t.Errorf("want error message to contain %q, got %q", want, msg)
		}
	}
}

func TestCallSurfacesNestedErrorWithoutFieldErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"json":{"code":"NOT_FOUND","status":404,"message":"Service not found."}}`))
	}))
	defer srv.Close()

	err := NewClient(srv.URL, "token").Call(context.Background(), "services.app.deployService", map[string]any{}, nil)
	if err == nil {
		t.Fatal("want error, got nil")
	}
	if got := err.Error(); got != "[NOT_FOUND] Service not found." {
		t.Errorf("unexpected message: %q", got)
	}
}

func TestCallDecodesSuccessBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "token" {
			t.Errorf("want auth header forwarded, got %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if _, ok := body["json"]; !ok {
			t.Errorf("want input wrapped under json, got %v", body)
		}
		_, _ = w.Write([]byte(`{"json":{"name":"pods"}}`))
	}))
	defer srv.Close()

	var resp Response[struct {
		Name string `json:"name"`
	}]
	if err := NewClient(srv.URL, "token").Call(context.Background(), "projects.inspectProject", map[string]any{"projectName": "pods"}, &resp); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.JSON.Name != "pods" {
		t.Errorf("want pods, got %q", resp.JSON.Name)
	}
}

func TestCallReportsUnparseableBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`<html>gateway blew up</html>`))
	}))
	defer srv.Close()

	err := NewClient(srv.URL, "token").Call(context.Background(), "projects.listProjects", nil, nil)
	if err == nil {
		t.Fatal("want error, got nil")
	}
	if !strings.Contains(err.Error(), "HTTP 502") {
		t.Errorf("want raw status in message, got %q", err.Error())
	}
}

// asAPIError is a local errors.As shim to keep the assertion readable.
func asAPIError(err error, target **APIError) bool {
	if e, ok := err.(*APIError); ok {
		*target = e
		return true
	}
	return false
}
