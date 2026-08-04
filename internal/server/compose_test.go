package server

import (
	"context"
	"strings"
	"testing"

	pb "github.com/igun997/deploy-everything/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"
)

func TestSanitizeComposeRemovesPortsStructurally(t *testing.T) {
	input := `services:
  web:
    image: nginx:alpine
    "ports":
      - "8080:80"
    expose:
      - 80
  api: {image: api:latest, ports: [{target: 3000, published: 3000}]}
`

	got, err := sanitizeCompose(input)
	if err != nil {
		t.Fatalf("sanitize: %v", err)
	}

	var compose map[string]any
	if err := yaml.Unmarshal([]byte(got), &compose); err != nil {
		t.Fatalf("sanitized output is invalid YAML: %v", err)
	}
	services := compose["services"].(map[string]any)
	for name, raw := range services {
		service := raw.(map[string]any)
		if _, exists := service["ports"]; exists {
			t.Errorf("service %s still has ports: %v", name, service["ports"])
		}
	}
	web := services["web"].(map[string]any)
	if _, exists := web["expose"]; !exists {
		t.Error("expose was removed with ports")
	}
}

func TestSanitizeComposeResolvesMergedPorts(t *testing.T) {
	input := `x-defaults: &defaults
  ports:
    - "8080:80"
services:
  web:
    <<: *defaults
    image: nginx:alpine
`
	got, err := sanitizeCompose(input)
	if err != nil {
		t.Fatalf("sanitize: %v", err)
	}
	var compose map[string]any
	if err := yaml.Unmarshal([]byte(got), &compose); err != nil {
		t.Fatalf("sanitized output is invalid YAML: %v", err)
	}
	web := compose["services"].(map[string]any)["web"].(map[string]any)
	if _, exists := web["ports"]; exists {
		t.Fatalf("merged ports bypassed sanitizer: %s", got)
	}
}

func TestSanitizeComposeRejectsHostNetworking(t *testing.T) {
	input := `services:
  web:
    image: nginx
    network_mode: host
`
	_, err := sanitizeCompose(input)
	if err == nil || !strings.Contains(err.Error(), "network_mode host is not allowed") {
		t.Fatalf("want host-network rejection, got %v", err)
	}
}

func TestSanitizeComposeRejectsInvalidShape(t *testing.T) {
	for name, input := range map[string]string{
		"invalid yaml":     "services: [",
		"missing services": "volumes: {}",
		"services not map": "services: []",
		"service not map":  "services:\n  web: nginx",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := sanitizeCompose(input); err == nil {
				t.Fatalf("want error for %q", input)
			}
		})
	}
}

func TestSanitizeComposeKeepsEnvironmentStrings(t *testing.T) {
	input := `services:
  web:
    image: nginx
    environment:
      PORTS_LABEL: "ports: must stay inside values"
`
	got, err := sanitizeCompose(input)
	if err != nil {
		t.Fatalf("sanitize: %v", err)
	}
	if !strings.Contains(got, "ports: must stay inside values") {
		t.Fatalf("environment value was corrupted: %s", got)
	}
}

func TestDomainTargetSupportsLegacyRemoveDomain(t *testing.T) {
	domains := []map[string]any{
		{
			"id": "app-domain",
			"serviceDestination": map[string]any{
				"projectName": "pods",
				"serviceName": "api",
			},
		},
		{
			"id": "compose-domain",
			"serviceDestination": map[string]any{
				"projectName":    "pods",
				"serviceName":    "stack",
				"composeService": "web",
			},
		},
	}

	project, service, svcType := domainTarget(domains, "app-domain")
	if project != "pods" || service != "api" || svcType != "app" {
		t.Fatalf("unexpected app target: %s/%s (%s)", project, service, svcType)
	}
	project, service, svcType = domainTarget(domains, "compose-domain")
	if project != "pods" || service != "stack" || svcType != "compose" {
		t.Fatalf("unexpected compose target: %s/%s (%s)", project, service, svcType)
	}
	project, service, svcType = domainTarget(domains, "missing")
	if project != "" || service != "" || svcType != "" {
		t.Fatalf("missing domain returned target: %s/%s (%s)", project, service, svcType)
	}

	// Caller supplies project/service but omits type: authoritative compose
	// destination still wins, preventing an app redeploy after deletion.
	project, service, svcType, found, err := resolveDomainTarget(domains, "compose-domain", "pods", "stack", "")
	if err != nil || !found || project != "pods" || service != "stack" || svcType != "compose" {
		t.Fatalf("compose inference failed: %s/%s (%s), found=%v err=%v", project, service, svcType, found, err)
	}

	if _, _, _, _, err := resolveDomainTarget(domains, "compose-domain", "pods", "stack", "app"); err == nil {
		t.Fatal("want stale service type mismatch error")
	}

	// Already-deleted retry is possible with explicit target context.
	project, service, svcType, found, err = resolveDomainTarget(domains, "missing", "pods", "stack", "compose")
	if err != nil || found || project != "pods" || service != "stack" || svcType != "compose" {
		t.Fatalf("idempotent retry target failed: %s/%s (%s), found=%v err=%v", project, service, svcType, found, err)
	}
}

func TestUpdateResourcesRequiresResources(t *testing.T) {
	s := &PaaSServer{}
	_, err := s.UpdateResources(context.Background(), &pb.UpdateResourcesRequest{
		Project: "pods",
		Service: "api",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument, got %v", err)
	}
}
