package server

import (
	"context"
	"strings"
	"testing"

	"github.com/igun997/deploy-everything/internal/easypanel"
	pb "github.com/igun997/deploy-everything/proto"
)

func TestRedactEnvValuesKeepsKeysAndStructure(t *testing.T) {
	in := "# panel config\nAPI_KEY=super-secret\nEMPTY=\nPORT=8080\n\nNOT_AN_ASSIGNMENT\nURL=https://example.com/a=b"
	want := "# panel config\nAPI_KEY=<redacted>\nEMPTY=<redacted>\nPORT=<redacted>\n\nNOT_AN_ASSIGNMENT\nURL=<redacted>"

	if got := redactEnvValues(in); got != want {
		t.Errorf("redactEnvValues:\n got %q\nwant %q", got, want)
	}
	if got := redactEnvValues(""); got != "" {
		t.Errorf("empty env should stay empty, got %q", got)
	}
}

const envInspectResponse = `{"json":{"name":"api","type":"app","enabled":true,` +
	`"env":"API_KEY=super-secret\nPORT=8080"}}`

func TestGetServiceStatusRedactsEnvByDefault(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.AppRoute(easypanel.ProcInspectService): envInspectResponse,
		easypanel.RouteListDomains:                       `{"json":[]}`,
		easypanel.RouteGetDockerContainers:               `{"json":[]}`,
	})

	resp, err := panel.newServer().GetServiceStatus(context.Background(), &pb.GetServiceStatusRequest{
		Project: "pods", Service: "api",
	})
	if err != nil {
		t.Fatalf("GetServiceStatus: %v", err)
	}
	if strings.Contains(resp.Env, "super-secret") {
		t.Errorf("env values must not leak by default, got %q", resp.Env)
	}
	for _, want := range []string{"API_KEY=<redacted>", "PORT=<redacted>"} {
		if !strings.Contains(resp.Env, want) {
			t.Errorf("want %q in redacted env, got %q", want, resp.Env)
		}
	}
}

func TestGetServiceStatusReturnsEnvOnRequest(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.AppRoute(easypanel.ProcInspectService): envInspectResponse,
		easypanel.RouteListDomains:                       `{"json":[]}`,
		easypanel.RouteGetDockerContainers:               `{"json":[]}`,
	})

	resp, err := panel.newServer().GetServiceStatus(context.Background(), &pb.GetServiceStatusRequest{
		Project: "pods", Service: "api", IncludeEnv: true,
	})
	if err != nil {
		t.Fatalf("GetServiceStatus: %v", err)
	}
	if resp.Env != "API_KEY=super-secret\nPORT=8080" {
		t.Errorf("want clear-text env when include_env is set, got %q", resp.Env)
	}
}
