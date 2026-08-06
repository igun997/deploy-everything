package server

import (
	"context"
	"strings"
	"testing"

	"github.com/igun997/deploy-everything/internal/easypanel"
	pb "github.com/igun997/deploy-everything/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const logsEnabled = `{"json":{"enabled":true,"retentionType":"days","retentionValue":7}}`

func TestGetLogsRejectsDisabledLogAggregation(t *testing.T) {
	// An unconfigured panel answers logs.getSettings with null and its query
	// route with an opaque "fetch failed". The precheck turns that into a
	// FailedPrecondition the caller can act on.
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings: `{"json":null}`,
	})

	_, err := panel.newServer().GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "hermes", ServiceType: "compose",
	})
	if err == nil {
		t.Fatal("want error when log aggregation is disabled")
	}
	if got := status.Code(err); got != codes.FailedPrecondition {
		t.Errorf("want FailedPrecondition, got %s: %v", got, err)
	}
	if panel.callCount(easypanel.RouteQueryComposeLogs) != 0 {
		t.Error("query route must not be called when log aggregation is disabled")
	}
}

func TestGetLogsMapsUnreachableLogStore(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings:  logsEnabled,
		easypanel.RouteQueryServiceLogs: `!400 {"json":{"code":"BAD_REQUEST","status":400,"message":"fetch failed"}}`,
	})

	_, err := panel.newServer().GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api",
	})
	if err == nil {
		t.Fatal("want error when the panel cannot reach Loki")
	}
	if got := status.Code(err); got != codes.FailedPrecondition {
		t.Errorf("want FailedPrecondition, got %s: %v", got, err)
	}
	if !strings.Contains(err.Error(), "easypanel-loki") {
		t.Errorf("want the hint to name the log store service, got %q", err.Error())
	}
}

func TestGetLogsClampsLimitToPanelMaximum(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings:  logsEnabled,
		easypanel.RouteQueryServiceLogs: `{"json":{"entries":[]}}`,
	})
	srv := panel.newServer()

	if _, err := srv.GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api", Limit: 5000,
	}); err != nil {
		t.Fatalf("GetLogs: %v", err)
	}
	if got := panel.input(easypanel.RouteQueryServiceLogs, 0)["limit"]; got != float64(maxLogLimit) {
		t.Errorf("want limit clamped to %d, got %v", maxLogLimit, got)
	}

	if _, err := srv.GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api",
	}); err != nil {
		t.Fatalf("GetLogs: %v", err)
	}
	if got := panel.input(easypanel.RouteQueryServiceLogs, 1)["limit"]; got != float64(defaultLogLimit) {
		t.Errorf("want default limit %d, got %v", defaultLogLimit, got)
	}
}

func TestGetLogsForwardsFiltersAndComposeService(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings: logsEnabled,
		easypanel.RouteQueryComposeLogs: `{"json":{"entries":[{"stream":{"stream":"stdout","detected_level":"info"},` +
			`"values":[["1700000000000000100","hello"]]}]}}`,
	})

	resp, err := panel.newServer().GetLogs(context.Background(), &pb.GetLogsRequest{
		Project:        "pods",
		Service:        "hermes",
		ServiceType:    "compose",
		ComposeService: "agent",
		Stream:         "stdout",
		Levels:         []string{"info", "error"},
		Search:         "boot",
		Start:          "1700000000000000000",
		End:            "1700000000000000999",
	})
	if err != nil {
		t.Fatalf("GetLogs: %v", err)
	}
	if resp.Logs != "hello" || len(resp.Entries) != 1 {
		t.Errorf("unexpected response: %+v", resp)
	}

	in := panel.input(easypanel.RouteQueryComposeLogs, 0)
	if in["composeInternalService"] != "agent" {
		t.Errorf("want composeInternalService agent, got %v", in["composeInternalService"])
	}
	for key, want := range map[string]any{
		"stream": "stdout",
		"search": "boot",
		"start":  "1700000000000000000",
		"end":    "1700000000000000999",
	} {
		if in[key] != want {
			t.Errorf("want %s=%v, got %v", key, want, in[key])
		}
	}
	levels, ok := in["levels"].([]any)
	if !ok || len(levels) != 2 || levels[0] != "info" {
		t.Errorf("want levels [info error], got %v", in["levels"])
	}
}

func TestGetLogsOmitsUnsetFilters(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings:  logsEnabled,
		easypanel.RouteQueryServiceLogs: `{"json":{"entries":[]}}`,
	})

	if _, err := panel.newServer().GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api",
	}); err != nil {
		t.Fatalf("GetLogs: %v", err)
	}

	in := panel.input(easypanel.RouteQueryServiceLogs, 0)
	for _, key := range []string{"stream", "levels", "search", "start", "end", "composeInternalService"} {
		if _, present := in[key]; present {
			t.Errorf("did not expect %s in the panel input: %v", key, in)
		}
	}
}

func TestGetLogsRejectsInvalidStream(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings:  logsEnabled,
		easypanel.RouteQueryServiceLogs: `{"json":{"entries":[]}}`,
	})

	_, err := panel.newServer().GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api", Stream: "stdio",
	})
	if got := status.Code(err); got != codes.InvalidArgument {
		t.Errorf("want InvalidArgument, got %s: %v", got, err)
	}
	if panel.callCount(easypanel.RouteQueryServiceLogs) != 0 {
		t.Error("invalid stream must be rejected before calling the panel")
	}
}

// Enabling log aggregation must take effect on the next call: the disabled
// precheck drops the cached settings instead of waiting out the cache TTL.
func TestGetLogsRechecksSettingsAfterDisabledResult(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.RouteLogsGetSettings:  `{"json":null}`,
		easypanel.RouteQueryServiceLogs: `{"json":{"entries":[{"stream":{},"values":[["1","up"]]}]}}`,
	})
	srv := panel.newServer()

	if _, err := srv.GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api",
	}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("want FailedPrecondition on the first call, got %v", err)
	}

	panel.set(easypanel.RouteLogsGetSettings, logsEnabled)

	resp, err := srv.GetLogs(context.Background(), &pb.GetLogsRequest{
		Project: "pods", Service: "api",
	})
	if err != nil {
		t.Fatalf("GetLogs after enabling aggregation: %v", err)
	}
	if resp.Logs != "up" {
		t.Errorf("want logs after enabling aggregation, got %q", resp.Logs)
	}
	if got := panel.callCount(easypanel.RouteLogsGetSettings); got != 2 {
		t.Errorf("want the settings route re-queried, got %d calls", got)
	}
}
