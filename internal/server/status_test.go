package server

import (
	"context"
	"testing"

	"github.com/igun997/deploy-everything/internal/easypanel"
	pb "github.com/igun997/deploy-everything/proto"
)

// A compose service: the panel's inspect route carries no image, so the running
// state and image have to come from the Docker container view.
func TestGetServiceStatusReportsRunningComposeContainers(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.ComposeRoute(easypanel.ProcInspectService): `{"json":{"name":"hermes","type":"compose","enabled":true,"source":{"content":"services:\n  agent:\n    image: demo\n"}}}`,
		easypanel.RouteListDomains:                           `{"json":[{"host":"hermes.example.host"}]}`,
		easypanel.RouteComposeDockerServices:                 `{"json":["agent"]}`,
		easypanel.RouteGetDockerContainers: `{"json":[{"Id":"abc123","Names":["/pods_hermes-agent-1"],` +
			`"Image":"demo:1","State":"running","Status":"Up 2 hours","Created":1785849830}]}`,
	})

	resp, err := panel.newServer().GetServiceStatus(context.Background(), &pb.GetServiceStatusRequest{
		Project: "pods", Service: "hermes", ServiceType: "compose",
	})
	if err != nil {
		t.Fatalf("GetServiceStatus: %v", err)
	}

	if resp.Status != serviceStatusRunning {
		t.Errorf("want status running, got %q", resp.Status)
	}
	if resp.RunningContainers != 1 {
		t.Errorf("want 1 running container, got %d", resp.RunningContainers)
	}
	if len(resp.Containers) != 1 {
		t.Fatalf("want 1 container entry, got %d", len(resp.Containers))
	}
	c := resp.Containers[0]
	if c.Name != "pods_hermes-agent-1" {
		t.Errorf("want the Docker name slash stripped, got %q", c.Name)
	}
	if c.Id != "abc123" || c.State != "running" || c.Status != "Up 2 hours" || c.Created != 1785849830 {
		t.Errorf("unexpected container payload: %+v", c)
	}
	// Compose config has no top-level image, so it falls back to the container.
	if resp.Image != "demo:1" {
		t.Errorf("want image from container, got %q", resp.Image)
	}
	if len(resp.ComposeServices) != 1 || resp.ComposeServices[0] != "agent" {
		t.Errorf("want compose services [agent], got %v", resp.ComposeServices)
	}

	// The container query is keyed by <project>_<service>.
	if got := panel.input(easypanel.RouteGetDockerContainers, 0)["service"]; got != "pods_hermes" {
		t.Errorf("want service pods_hermes, got %v", got)
	}
}

// The panel returns only running containers, so an empty list means stopped.
func TestGetServiceStatusReportsStoppedWhenNoContainers(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.AppRoute(easypanel.ProcInspectService): `{"json":{"name":"api","type":"app","enabled":true,"source":{"image":"nginx:alpine"}}}`,
		easypanel.RouteListDomains:                       `{"json":[]}`,
		easypanel.RouteGetDockerContainers:               `{"json":[]}`,
	})

	resp, err := panel.newServer().GetServiceStatus(context.Background(), &pb.GetServiceStatusRequest{
		Project: "pods", Service: "api",
	})
	if err != nil {
		t.Fatalf("GetServiceStatus: %v", err)
	}
	if resp.Status != serviceStatusStopped {
		t.Errorf("want status stopped, got %q", resp.Status)
	}
	if resp.RunningContainers != 0 || len(resp.Containers) != 0 {
		t.Errorf("want no containers, got %d", resp.RunningContainers)
	}
	// Stored config still wins for the image.
	if resp.Image != "nginx:alpine" {
		t.Errorf("want configured image, got %q", resp.Image)
	}
	// App services have no compose service list.
	if len(resp.ComposeServices) != 0 {
		t.Errorf("want no compose services, got %v", resp.ComposeServices)
	}
}

// A refused container query must not fail the whole call: stored configuration
// is still worth returning.
func TestGetServiceStatusFallsBackToUnknownStatus(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		easypanel.AppRoute(easypanel.ProcInspectService): `{"json":{"name":"api","type":"app","enabled":true}}`,
		easypanel.RouteListDomains:                       `{"json":[]}`,
		easypanel.RouteGetDockerContainers:               `!400 {"json":{"code":"FORBIDDEN","status":403,"message":"Not authorized"}}`,
	})

	resp, err := panel.newServer().GetServiceStatus(context.Background(), &pb.GetServiceStatusRequest{
		Project: "pods", Service: "api",
	})
	if err != nil {
		t.Fatalf("GetServiceStatus should tolerate a failed container query: %v", err)
	}
	if resp.Status != serviceStatusUnknown {
		t.Errorf("want status unknown, got %q", resp.Status)
	}
	if resp.Name != "api" {
		t.Errorf("want configuration preserved, got %+v", resp)
	}
}
