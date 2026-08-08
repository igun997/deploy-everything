package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/igun997/deploy-everything/internal/easypanel"
)

// fakePanel is a stand-in Easypanel that answers /api/trpc/<route> from a
// canned response table and records the decoded input of every call.
type fakePanel struct {
	t         *testing.T
	responses map[string]string
	mu        sync.Mutex
	calls     map[string][]map[string]any
	server    *httptest.Server
}

func newFakePanel(t *testing.T, responses map[string]string) *fakePanel {
	t.Helper()
	p := &fakePanel{
		t:         t,
		responses: responses,
		calls:     map[string][]map[string]any{},
	}
	p.server = httptest.NewServer(http.HandlerFunc(p.handle))
	t.Cleanup(p.server.Close)
	return p
}

func (p *fakePanel) handle(w http.ResponseWriter, r *http.Request) {
	route := strings.TrimPrefix(r.URL.Path, "/api/trpc/")

	body, _ := io.ReadAll(r.Body)
	var envelope struct {
		JSON map[string]any `json:"json"`
	}
	_ = json.Unmarshal(body, &envelope)

	p.mu.Lock()
	p.calls[route] = append(p.calls[route], envelope.JSON)
	p.mu.Unlock()

	p.mu.Lock()
	resp, ok := p.responses[route]
	p.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"json":{"code":"NOT_FOUND","status":404,"message":"route ` + route + ` not stubbed"}}`))
		return
	}
	if strings.HasPrefix(resp, "!") {
		// "!<status> <body>" returns an error response with that HTTP status.
		parts := strings.SplitN(strings.TrimPrefix(resp, "!"), " ", 2)
		code, err := strconv.Atoi(parts[0])
		if err != nil {
			code = http.StatusBadRequest
		}
		w.WriteHeader(code)
		if len(parts) == 2 {
			_, _ = w.Write([]byte(parts[1]))
		}
		return
	}
	_, _ = w.Write([]byte(resp))
}

// input returns the decoded input of the nth call to route.
func (p *fakePanel) input(route string, n int) map[string]any {
	p.t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	calls := p.calls[route]
	if len(calls) <= n {
		p.t.Fatalf("route %s was called %d times, wanted call %d", route, len(calls), n+1)
	}
	return calls[n]
}

// set replaces the canned response for a route mid-test.
func (p *fakePanel) set(route, response string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.responses[route] = response
}

func (p *fakePanel) callCount(route string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls[route])
}

func (p *fakePanel) newServer() *PaaSServer {
	return NewPaaSServer(easypanel.NewClient(p.server.URL, "token"), "example.host", "custom.host")
}
