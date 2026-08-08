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

var (
	routeComposeUpdateSource = easypanel.ComposeRoute(easypanel.ProcUpdateSourceInline)
	routeComposeDeploy       = easypanel.ComposeRoute(easypanel.ProcDeployService)
)

const composeWithHostPorts = `services:
  agent:
    image: nginx
    ports:
      - "8080:80"
    expose:
      - "8642"
`

func okPanel(t *testing.T) *fakePanel {
	t.Helper()
	return newFakePanel(t, map[string]string{
		routeComposeUpdateSource: `{"json":null}`,
		routeComposeDeploy:       `{"json":null}`,
	})
}

func TestUpdateComposeSourceSendsOnlyPanelFieldsAndDeploys(t *testing.T) {
	panel := okPanel(t)

	resp, err := panel.newServer().UpdateComposeSource(context.Background(), &pb.UpdateComposeSourceRequest{
		Project: "pods", Service: "hermes-a1", ComposeContent: composeWithHostPorts,
	})
	if err != nil {
		t.Fatalf("UpdateComposeSource: %v", err)
	}
	if !resp.Deployed || resp.Status != "deploying" {
		t.Errorf("want deployed=true status=deploying, got %v/%q", resp.Deployed, resp.Status)
	}

	in := panel.input(routeComposeUpdateSource, 0)
	// The panel's zod schema accepts only these three fields.
	if len(in) != 3 {
		t.Errorf("want exactly 3 input fields, got %d: %v", len(in), in)
	}
	if _, ok := in["composeFile"]; ok {
		t.Error("composeFile is not in the panel schema and must not be sent")
	}
	if in["projectName"] != "pods" || in["serviceName"] != "hermes-a1" {
		t.Errorf("wrong identifiers: %v", in)
	}

	content, _ := in["content"].(string)
	if strings.Contains(content, "8080:80") {
		t.Error("host-published ports must be stripped before reaching the panel")
	}
	if !strings.Contains(content, "8642") {
		t.Error("expose must survive sanitizing")
	}

	if panel.callCount(routeComposeDeploy) != 1 {
		t.Errorf("want 1 deploy call, got %d", panel.callCount(routeComposeDeploy))
	}
}

func TestUpdateComposeSourceSkipDeploy(t *testing.T) {
	panel := okPanel(t)

	resp, err := panel.newServer().UpdateComposeSource(context.Background(), &pb.UpdateComposeSourceRequest{
		Project: "pods", Service: "hermes-a1", ComposeContent: composeWithHostPorts, SkipDeploy: true,
	})
	if err != nil {
		t.Fatalf("UpdateComposeSource: %v", err)
	}
	if resp.Deployed || resp.Status != "stored" {
		t.Errorf("want deployed=false status=stored, got %v/%q", resp.Deployed, resp.Status)
	}
	if panel.callCount(routeComposeUpdateSource) != 1 {
		t.Error("content must still be written when the deploy is skipped")
	}
	if got := panel.callCount(routeComposeDeploy); got != 0 {
		t.Errorf("skipDeploy must not deploy, got %d deploy calls", got)
	}
}

func TestUpdateComposeSourceMapsMissingServiceToNotFound(t *testing.T) {
	// The panel answers NOT_FOUND for a missing service and for a service of a
	// different type, since each type only inspects its own.
	panel := newFakePanel(t, map[string]string{
		routeComposeUpdateSource: `!404 {"json":{"code":"NOT_FOUND","status":404,"message":"Service not found."}}`,
	})

	_, err := panel.newServer().UpdateComposeSource(context.Background(), &pb.UpdateComposeSourceRequest{
		Project: "pods", Service: "ghost", ComposeContent: composeWithHostPorts,
	})
	if err == nil {
		t.Fatal("want an error for a service that does not exist")
	}
	if got := status.Code(err); got != codes.NotFound {
		t.Errorf("want NotFound, got %s: %v", got, err)
	}
	if !strings.Contains(err.Error(), "DeployCompose") {
		t.Errorf("the error should point at the RPC that creates the service, got %q", err.Error())
	}
	if panel.callCount(routeComposeDeploy) != 0 {
		t.Error("a failed content write must not be followed by a deploy")
	}
}

func TestUpdateComposeSourceRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		req  *pb.UpdateComposeSourceRequest
	}{
		{"no project", &pb.UpdateComposeSourceRequest{Service: "a", ComposeContent: composeWithHostPorts}},
		{"no service", &pb.UpdateComposeSourceRequest{Project: "p", ComposeContent: composeWithHostPorts}},
		{"empty content", &pb.UpdateComposeSourceRequest{Project: "p", Service: "a", ComposeContent: "   \n"}},
		{"not yaml", &pb.UpdateComposeSourceRequest{Project: "p", Service: "a", ComposeContent: "\tnot: [yaml"}},
		{"no services key", &pb.UpdateComposeSourceRequest{Project: "p", Service: "a", ComposeContent: "version: \"3\"\n"}},
		{"host networking", &pb.UpdateComposeSourceRequest{Project: "p", Service: "a",
			ComposeContent: "services:\n  a:\n    image: nginx\n    network_mode: host\n"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			panel := okPanel(t)
			_, err := panel.newServer().UpdateComposeSource(context.Background(), tc.req)
			if err == nil {
				t.Fatal("want InvalidArgument")
			}
			if got := status.Code(err); got != codes.InvalidArgument {
				t.Errorf("want InvalidArgument, got %s: %v", got, err)
			}
			if panel.callCount(routeComposeUpdateSource) != 0 {
				t.Error("invalid input must be rejected before the panel is called")
			}
		})
	}
}

func TestUpdateComposeSourceReportsDeployFailure(t *testing.T) {
	panel := newFakePanel(t, map[string]string{
		routeComposeUpdateSource: `{"json":null}`,
		routeComposeDeploy:       `!400 {"json":{"code":"BAD_REQUEST","status":400,"message":"deploy is already running"}}`,
	})

	_, err := panel.newServer().UpdateComposeSource(context.Background(), &pb.UpdateComposeSourceRequest{
		Project: "pods", Service: "hermes-a1", ComposeContent: composeWithHostPorts,
	})
	if err == nil {
		t.Fatal("want the deploy failure surfaced")
	}
	if !strings.Contains(err.Error(), "deploy") {
		t.Errorf("want the deploy step named in the error, got %q", err.Error())
	}
}
