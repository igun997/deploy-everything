package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/igun997/deploy-everything/internal/auth"
	"github.com/igun997/deploy-everything/internal/easypanel"
	"github.com/igun997/deploy-everything/internal/server"
	pb "github.com/igun997/deploy-everything/proto"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	grpcstatus "google.golang.org/grpc/status"
)

func init() {
	_ = godotenv.Load()
}

func startTestServer(t *testing.T) (pb.PaaSClient, func()) {
	t.Helper()

	endpoint := os.Getenv("EASYPANEL_ENDPOINT")
	token := os.Getenv("EASYPANEL_API_KEY")
	if endpoint == "" || token == "" {
		t.Skip("EASYPANEL_ENDPOINT or EASYPANEL_API_KEY not set")
	}

	ep := easypanel.NewClient(endpoint, token)
	validTokens := []string{"e2e-test-token"}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(auth.Interceptor(validTokens)),
	)

	paasServer := server.NewPaaSServer(ep, "cv911b.easypanel.host", "srv-opc.ciptadusa.com")
	pb.RegisterPaaSServer(grpcServer, paasServer)

	lis, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	go grpcServer.Serve(lis)

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	client := pb.NewPaaSClient(conn)
	cleanup := func() {
		conn.Close()
		grpcServer.Stop()
	}

	return client, cleanup
}

func authCtx() context.Context {
	md := metadata.Pairs("authorization", "e2e-test-token")
	return metadata.NewOutgoingContext(context.Background(), md)
}

func badAuthCtx() context.Context {
	md := metadata.Pairs("authorization", "wrong-token")
	return metadata.NewOutgoingContext(context.Background(), md)
}

func noAuthCtx() context.Context {
	return context.Background()
}

func httpCheck(url string) int {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

// TestGRPC_AuthReject verifies auth interceptor rejects bad/missing tokens
func TestGRPC_AuthReject(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	// No auth
	_, err := client.ListServices(noAuthCtx(), &pb.ListServicesRequest{Project: "pods"})
	if err == nil {
		t.Fatal("expected error with no auth")
	}
	t.Logf("✓ No auth rejected: %v", err)

	// Wrong token
	_, err = client.ListServices(badAuthCtx(), &pb.ListServicesRequest{Project: "pods"})
	if err == nil {
		t.Fatal("expected error with wrong token")
	}
	t.Logf("✓ Wrong token rejected: %v", err)

	// Valid token
	resp, err := client.ListServices(authCtx(), &pb.ListServicesRequest{Project: "pods"})
	if err != nil {
		t.Fatalf("valid token should work: %v", err)
	}
	t.Logf("✓ Valid token accepted, got %d services", len(resp.Services))
}

// TestGRPC_DeployContainerE2E full container lifecycle via gRPC
func TestGRPC_DeployContainerE2E(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx := authCtx()
	project := "pods"
	service := "grpc-e2e"

	// Cleanup previous run
	client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})

	// 1. Deploy container
	t.Log("Step 1: DeployContainer")
	deployResp, err := client.DeployContainer(ctx, &pb.DeployContainerRequest{
		Project: project,
		Service: service,
		Image:   "nginx:alpine",
		Env:     map[string]string{"APP_MODE": "test", "PORT": "80"},
		Port:    80,
	})
	if err != nil {
		t.Fatalf("DeployContainer: %v", err)
	}
	t.Logf("  ✓ serviceId=%s", deployResp.ServiceId)
	t.Logf("  ✓ defaultDomain=%s", deployResp.DefaultDomain)
	t.Logf("  ✓ deployUrl=%s", deployResp.DeployUrl)

	if deployResp.DefaultDomain == "" {
		t.Fatal("  ✗ missing default domain")
	}

	// 2. Get status
	t.Log("Step 2: GetServiceStatus")
	status, err := client.GetServiceStatus(ctx, &pb.GetServiceStatusRequest{
		Project: project, Service: service, ServiceType: "app",
	})
	if err != nil {
		t.Fatalf("GetServiceStatus: %v", err)
	}
	t.Logf("  ✓ name=%s type=%s enabled=%v image=%s", status.Name, status.Type, status.Enabled, status.Image)
	if status.Image != "nginx:alpine" {
		t.Fatalf("  ✗ expected image nginx:alpine, got %s", status.Image)
	}
	if len(status.Domains) == 0 {
		t.Fatal("  ✗ no domains")
	}
	t.Logf("  ✓ domains=%v", status.Domains)

	// 3. Add custom domain
	t.Log("Step 3: AddDomain")
	addResp, err := client.AddDomain(ctx, &pb.AddDomainRequest{
		Project: project,
		Service: service,
		Host:    "grpc-e2e.srv-opc.ciptadusa.com",
		Port:    80,
		Https:   true,
	})
	if err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	t.Logf("  ✓ domainId=%s host=%s", addResp.DomainId, addResp.Host)

	// 4. List domains (should be 2 now)
	t.Log("Step 4: ListDomains")
	domainsResp, err := client.ListDomains(ctx, &pb.ListDomainsRequest{
		Project: project, Service: service,
	})
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if len(domainsResp.Domains) != 2 {
		t.Fatalf("  ✗ expected 2 domains, got %d", len(domainsResp.Domains))
	}
	for _, d := range domainsResp.Domains {
		t.Logf("  ✓ %s (id=%s, port=%d)", d.Host, d.Id, d.Port)
	}

	// 5. UpdateEnv
	t.Log("Step 5: UpdateEnv")
	_, err = client.UpdateEnv(ctx, &pb.UpdateEnvRequest{
		Project:     project,
		Service:     service,
		ServiceType: "app",
		Env:         map[string]string{"APP_MODE": "production", "PORT": "80", "NEW_VAR": "hello"},
	})
	if err != nil {
		t.Fatalf("UpdateEnv: %v", err)
	}
	t.Log("  ✓ env updated")

	// 6. Verify HTTP
	t.Log("Step 6: Verify HTTP (waiting 12s)")
	time.Sleep(12 * time.Second)

	code := httpCheck("https://" + deployResp.DefaultDomain + "/")
	if code == 0 {
		t.Log("  ⚠ could not reach default domain (may need more time)")
	} else {
		t.Logf("  ✓ default domain HTTP %d", code)
	}

	code = httpCheck("https://grpc-e2e.srv-opc.ciptadusa.com/")
	if code == 0 {
		t.Log("  ⚠ could not reach custom domain")
	} else {
		t.Logf("  ✓ custom domain HTTP %d", code)
	}

	// 7. Scale
	t.Log("Step 7: ScaleService")
	_, err = client.ScaleService(ctx, &pb.ScaleServiceRequest{
		Project: project, Service: service, ServiceType: "app", Replicas: 1,
	})
	if err != nil {
		t.Fatalf("ScaleService: %v", err)
	}
	t.Log("  ✓ scaled to 1 replica")

	// 8. Restart
	t.Log("Step 8: RestartService")
	_, err = client.RestartService(ctx, &pb.RestartServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})
	if err != nil {
		t.Fatalf("RestartService: %v", err)
	}
	t.Log("  ✓ restarted")

	// 9. Remove custom domain
	t.Log("Step 9: RemoveDomain")
	// Legacy clients only send domain_id. Server resolves target before delete,
	// then redeploys routing automatically.
	_, err = client.RemoveDomain(ctx, &pb.RemoveDomainRequest{DomainId: addResp.DomainId})
	if err != nil {
		t.Fatalf("RemoveDomain: %v", err)
	}
	t.Log("  ✓ custom domain removed")

	// 10. Destroy
	t.Log("Step 10: DestroyService")
	destroyResp, err := client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})
	if err != nil {
		t.Fatalf("DestroyService: %v", err)
	}
	t.Logf("  ✓ destroyed=%v", destroyResp.Success)

	t.Log("")
	t.Log("═══════════════════════════════════════════")
	t.Log("  gRPC CONTAINER E2E - ALL PASSED")
	t.Log("═══════════════════════════════════════════")
}

// TestGRPC_DeployComposeE2E full compose lifecycle via gRPC
func TestGRPC_DeployComposeE2E(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx := authCtx()
	project := "pods"
	service := "compose-e2e"

	// Cleanup
	client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "compose",
	})

	// Compose content WITH ports (server should strip them)
	compose := `services:
  web:
    image: nginx:alpine
    ports:
      - "80:80"
    environment:
      BACKEND_URL: http://api:5678
    depends_on:
      - api
  api:
    image: hashicorp/http-echo
    ports:
      - "5678:5678"
    command: ["-listen", ":5678", "-text", "hello from api"]
    expose:
      - "5678"
`

	// 1. Deploy compose
	t.Log("Step 1: DeployCompose (ports should be stripped)")
	deployResp, err := client.DeployCompose(ctx, &pb.DeployComposeRequest{
		Project:        project,
		Service:        service,
		ComposeContent: compose,
		Env:            map[string]string{"ENV_MODE": "e2e"},
		Domains: []*pb.ComposeDomain{
			{ComposeService: "web", Port: 80},
		},
	})
	if err != nil {
		t.Fatalf("DeployCompose: %v", err)
	}
	t.Logf("  ✓ serviceId=%s status=%s", deployResp.ServiceId, deployResp.Status)
	for _, dm := range deployResp.Domains {
		t.Logf("  ✓ %s -> %s:%d", dm.ComposeService, dm.Domain, dm.Port)
	}

	// 2. Get status
	t.Log("Step 2: GetServiceStatus")
	status, err := client.GetServiceStatus(ctx, &pb.GetServiceStatusRequest{
		Project: project, Service: service, ServiceType: "compose",
	})
	if err != nil {
		t.Fatalf("GetServiceStatus: %v", err)
	}
	t.Logf("  ✓ name=%s type=%s enabled=%v", status.Name, status.Type, status.Enabled)
	t.Logf("  ✓ domains=%v", status.Domains)

	// 3. List domains
	t.Log("Step 3: ListDomains")
	domainsResp, err := client.ListDomains(ctx, &pb.ListDomainsRequest{
		Project: project, Service: service,
	})
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	t.Logf("  ✓ %d domain(s)", len(domainsResp.Domains))
	for _, d := range domainsResp.Domains {
		t.Logf("    %s (compose=%s, port=%d)", d.Host, d.ComposeService, d.Port)
	}

	// 4. Wait and verify HTTP
	t.Log("Step 4: Waiting 15s for compose startup")
	time.Sleep(15 * time.Second)

	if len(deployResp.Domains) > 0 {
		host := deployResp.Domains[0].Domain
		code := httpCheck("https://" + host + "/")
		if code == 0 {
			t.Logf("  ⚠ could not reach %s (may need more time)", host)
		} else {
			t.Logf("  ✓ %s -> HTTP %d", host, code)
		}
	}

	// 5. Destroy
	t.Log("Step 5: DestroyService")
	_, err = client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "compose",
	})
	if err != nil {
		t.Fatalf("DestroyService: %v", err)
	}
	t.Log("  ✓ destroyed")

	t.Log("")
	t.Log("═══════════════════════════════════════════")
	t.Log("  gRPC COMPOSE E2E - ALL PASSED")
	t.Log("═══════════════════════════════════════════")
}

// TestGRPC_UpdateResources tests resource limit updates
func TestGRPC_UpdateResources(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx := authCtx()
	project := "pods"
	service := "res-e2e"

	// Cleanup
	client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})

	// Deploy with resources (limit + reservation)
	_, err := client.DeployContainer(ctx, &pb.DeployContainerRequest{
		Project: project,
		Service: service,
		Image:   "nginx:alpine",
		Port:    80,
		Resources: &pb.ResourceLimits{
			CpuLimit:          1.0,
			CpuReservation:    0.25,
			MemoryLimit:       512,
			MemoryReservation: 128,
		},
	})
	if err != nil {
		t.Fatalf("DeployContainer: %v", err)
	}
	t.Log("  ✓ deployed with cpu=1.0/0.25, mem=512/128")

	// Update resources
	_, err = client.UpdateResources(ctx, &pb.UpdateResourcesRequest{
		Project:     project,
		Service:     service,
		ServiceType: "app",
		Resources: &pb.ResourceLimits{
			CpuLimit:          2.0,
			CpuReservation:    0.5,
			MemoryLimit:       1024,
			MemoryReservation: 256,
		},
	})
	if err != nil {
		t.Fatalf("UpdateResources: %v", err)
	}
	t.Log("  ✓ updated to cpu=2.0/0.5, mem=1024/256")

	// Update deploy config
	_, err = client.UpdateDeploy(ctx, &pb.UpdateDeployRequest{
		Project:      project,
		Service:      service,
		ServiceType:  "app",
		Replicas:     2,
		ZeroDowntime: true,
	})
	if err != nil {
		t.Fatalf("UpdateDeploy: %v", err)
	}
	t.Log("  ✓ deploy config: replicas=2, zeroDowntime=true")

	// Cleanup
	_, err = client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})
	if err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	t.Log("  ✓ destroyed")
}

// TestGRPC_RuntimeStatusAndLogs covers the runtime half of GetServiceStatus and
// the log path. Log aggregation is a licensed panel feature, so the log
// assertions adapt: a panel without it must answer FailedPrecondition rather
// than leaking the panel's opaque "fetch failed".
func TestGRPC_RuntimeStatusAndLogs(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx := authCtx()
	project := "pods"
	service := "status-e2e"

	client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})

	if _, err := client.DeployContainer(ctx, &pb.DeployContainerRequest{
		Project: project,
		Service: service,
		Image:   "nginx:alpine",
		Port:    80,
		Env:     map[string]string{"API_KEY": "e2e-secret-value"},
	}); err != nil {
		t.Fatalf("DeployContainer: %v", err)
	}
	defer client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "app",
	})

	// Swarm needs a moment to report a running task.
	var status *pb.GetServiceStatusResponse
	for attempt := 0; attempt < 10; attempt++ {
		var err error
		status, err = client.GetServiceStatus(ctx, &pb.GetServiceStatusRequest{
			Project: project, Service: service, ServiceType: "app",
		})
		if err != nil {
			t.Fatalf("GetServiceStatus: %v", err)
		}
		if status.Status == "running" {
			break
		}
		time.Sleep(3 * time.Second)
	}

	if status.Status != "running" {
		t.Fatalf("  ✗ expected running status, got %q (containers=%d)", status.Status, status.RunningContainers)
	}
	if status.RunningContainers < 1 || len(status.Containers) < 1 {
		t.Fatalf("  ✗ expected at least one container, got %d", status.RunningContainers)
	}
	c := status.Containers[0]
	if c.Id == "" || c.Name == "" || c.State != "running" {
		t.Fatalf("  ✗ incomplete container payload: %+v", c)
	}
	t.Logf("  ✓ status=%s containers=%d first=%s (%s, %s)",
		status.Status, status.RunningContainers, c.Name, c.Image, c.Status)

	_, err := client.GetLogs(ctx, &pb.GetLogsRequest{
		Project: project, Service: service, ServiceType: "app", Limit: 10,
	})
	switch {
	case err == nil:
		t.Log("  ✓ GetLogs returned entries (panel log aggregation is enabled)")
	case grpcstatus.Code(err) == codes.FailedPrecondition:
		t.Logf("  ✓ GetLogs reported the panel precondition: %v", grpcstatus.Convert(err).Message())
	default:
		t.Fatalf("GetLogs: unexpected error: %v", err)
	}

	// Guardrail: an unsupported stream value must never reach the panel.
	_, err = client.GetLogs(ctx, &pb.GetLogsRequest{
		Project: project, Service: service, ServiceType: "app", Stream: "stdio",
	})
	if grpcstatus.Code(err) != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument for a bad stream, got %v", err)
	}
	t.Log("  ✓ invalid stream rejected locally")

	// Env values are secrets: they must not come back unless asked for.
	if strings.Contains(status.Env, "e2e-secret-value") {
		t.Fatalf("  ✗ env value leaked without include_env: %q", status.Env)
	}
	if !strings.Contains(status.Env, "API_KEY=<redacted>") {
		t.Fatalf("  ✗ expected redacted env key, got %q", status.Env)
	}
	withEnv, err := client.GetServiceStatus(ctx, &pb.GetServiceStatusRequest{
		Project: project, Service: service, ServiceType: "app", IncludeEnv: true,
	})
	if err != nil {
		t.Fatalf("GetServiceStatus(include_env): %v", err)
	}
	if !strings.Contains(withEnv.Env, "e2e-secret-value") {
		t.Fatalf("  ✗ include_env should return values, got %q", withEnv.Env)
	}
	t.Log("  ✓ env redacted by default, returned with include_env")
}

// TestGRPC_UpdateComposeSourceE2E covers the gap DeployCompose leaves: replacing
// the compose content of a service that already exists. DeployCompose calls
// createService first, which the panel rejects with "Service already exists."
func TestGRPC_UpdateComposeSourceE2E(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx := authCtx()
	project := "pods"
	service := "update-src-e2e"

	client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "compose",
	})
	defer client.DestroyService(ctx, &pb.DestroyServiceRequest{
		Project: project, Service: service, ServiceType: "compose",
	})

	// A missing service must not look like a transport failure.
	t.Log("Step 1: UpdateComposeSource on a service that does not exist")
	_, err := client.UpdateComposeSource(ctx, &pb.UpdateComposeSourceRequest{
		Project: project, Service: service,
		ComposeContent: "services:\n  web:\n    image: nginx:alpine\n",
	})
	if grpcstatus.Code(err) != codes.NotFound {
		t.Fatalf("want NotFound before the service exists, got %v", err)
	}
	t.Logf("  ✓ %v", err)

	t.Log("Step 2: DeployCompose to create it")
	if _, err := client.DeployCompose(ctx, &pb.DeployComposeRequest{
		Project: project, Service: service,
		ComposeContent: "services:\n  web:\n    image: nginx:alpine\n    expose:\n      - \"80\"\n",
	}); err != nil {
		t.Fatalf("DeployCompose: %v", err)
	}
	t.Log("  ✓ created")

	// DeployCompose cannot be reused to update: prove the failure this RPC fixes.
	t.Log("Step 3: DeployCompose again must fail on the existing service")
	if _, err := client.DeployCompose(ctx, &pb.DeployComposeRequest{
		Project: project, Service: service,
		ComposeContent: "services:\n  web:\n    image: nginx:alpine\n",
	}); err == nil {
		t.Fatal("want DeployCompose to reject an existing service")
	} else if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("want \"already exists\", got %v", err)
	}
	t.Log("  ✓ rejected as expected")

	// Host ports must still be stripped, expose kept, content replaced verbatim.
	updated := `services:
  web:
    image: httpd:alpine
    ports:
      - "8080:80"
    expose:
      - "80"
    environment:
      UPDATED_MARKER: update-src-e2e-ok
`
	t.Log("Step 4: UpdateComposeSource replaces the content")
	resp, err := client.UpdateComposeSource(ctx, &pb.UpdateComposeSourceRequest{
		Project: project, Service: service, ComposeContent: updated,
	})
	if err != nil {
		t.Fatalf("UpdateComposeSource: %v", err)
	}
	if !resp.Deployed {
		t.Errorf("want deployed=true, got %v (status=%q)", resp.Deployed, resp.Status)
	}
	t.Logf("  ✓ deployed=%v status=%s", resp.Deployed, resp.Status)

	// GetServiceStatus does not expose compose source, so read it from the panel.
	t.Log("Step 5: verify stored content")
	stored := composeSource(t, project, service)
	if !strings.Contains(stored, "update-src-e2e-ok") {
		t.Errorf("  ✗ new content not stored, source=%q", stored)
	}
	if !strings.Contains(stored, "httpd:alpine") {
		t.Errorf("  ✗ image not replaced, source=%q", stored)
	}
	if strings.Contains(stored, "8080:80") {
		t.Errorf("  ✗ host ports survived sanitizing, source=%q", stored)
	}
	t.Log("  ✓ content replaced, host ports stripped")

	t.Log("Step 6: skipDeploy stores without deploying")
	resp, err = client.UpdateComposeSource(ctx, &pb.UpdateComposeSourceRequest{
		Project: project, Service: service,
		ComposeContent: "services:\n  web:\n    image: nginx:alpine\n    expose:\n      - \"80\"\n",
		SkipDeploy:     true,
	})
	if err != nil {
		t.Fatalf("UpdateComposeSource(skipDeploy): %v", err)
	}
	if resp.Deployed || resp.Status != "stored" {
		t.Errorf("want deployed=false status=stored, got %v/%q", resp.Deployed, resp.Status)
	}
	stored = composeSource(t, project, service)
	if !strings.Contains(stored, "nginx:alpine") || strings.Contains(stored, "httpd:alpine") {
		t.Errorf("skipDeploy did not persist the replacement source: %q", stored)
	}
	t.Log("  ✓ stored without deploy")
}

// composeSource reads the compose content the panel has stored for a service.
func composeSource(t *testing.T, project, service string) string {
	t.Helper()
	ep := easypanel.NewClient(os.Getenv("EASYPANEL_ENDPOINT"), os.Getenv("EASYPANEL_API_KEY"))
	var resp easypanel.Response[struct {
		Source struct {
			Content string `json:"content"`
		} `json:"source"`
	}]
	if err := ep.Call(context.Background(), easypanel.ComposeRoute(easypanel.ProcInspectService), map[string]string{
		"projectName": project,
		"serviceName": service,
	}, &resp); err != nil {
		t.Fatalf("inspect compose source: %v", err)
	}
	return resp.JSON.Source.Content
}
