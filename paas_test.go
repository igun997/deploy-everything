package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

func init() {
	_ = godotenv.Load()
}

type testClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newTestClient() *testClient {
	return &testClient{
		baseURL: os.Getenv("EASYPANEL_ENDPOINT"),
		token:   os.Getenv("EASYPANEL_API_KEY"),
		http:    &http.Client{Timeout: 5 * time.Minute}, // compose deploys block on image pulls
	}
}

func (c *testClient) call(t *testing.T, route string, input any) map[string]any {
	t.Helper()
	body := map[string]any{"json": input}
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, c.baseURL+"/api/trpc/"+route, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("request %s: %v", route, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	var result map[string]any
	json.Unmarshal(respBody, &result)
	if resp.StatusCode >= 400 {
		t.Fatalf("%s returned %d: %s", route, resp.StatusCode, string(respBody))
	}
	return result
}

func (c *testClient) callErr(route string, input any) error {
	body := map[string]any{"json": input}
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, c.baseURL+"/api/trpc/"+route, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

const testProject = "pods"
const testService = "nginx-e2e"
const testImage = "nginx:alpine"

// Domains come from the environment: DEFAULT_DOMAIN is the panel's builtin
// wildcard ({project}-{service}.{DEFAULT_DOMAIN}) and CUSTOM_DOMAIN is your own.
func defaultPanelDomainOrSkip(t *testing.T) string {
	t.Helper()
	v := os.Getenv("DEFAULT_DOMAIN")
	if v == "" {
		t.Skip("DEFAULT_DOMAIN not set")
	}
	return v
}

func customBaseDomainOrSkip(t *testing.T) string {
	t.Helper()
	v := os.Getenv("CUSTOM_DOMAIN")
	if v == "" {
		t.Skip("CUSTOM_DOMAIN not set")
	}
	return v
}

// TestPaaSFlow validates the full PaaS lifecycle:
// 1. Create app service
// 2. Set Docker image
// 3. Deploy
// 4. Assign DEFAULT domain ({project}-{service}.{defaultPanelDomain})
// 5. Assign CUSTOM domain ({service}.{customBaseDomain})
// 6. Verify both domains respond HTTP 200
// 7. List domains
// 8. Delete domains
// 9. Destroy service
func TestPaaSFlow(t *testing.T) {
	if os.Getenv("EASYPANEL_ENDPOINT") == "" {
		t.Skip("EASYPANEL_ENDPOINT not set")
	}

	c := newTestClient()
	defaultPanelDomain := defaultPanelDomainOrSkip(t)
	customBaseDomain := customBaseDomainOrSkip(t)

	// Cleanup on failure
	defer func() {
		c.callErr("services.app.destroyService", map[string]string{"projectName": testProject, "serviceName": testService})
	}()

	// 1. Create app service
	t.Log("Step 1: Create app service")
	c.call(t, "services.app.createService", map[string]string{
		"projectName": testProject,
		"serviceName": testService,
	})
	t.Logf("  ✓ Service '%s/%s' created", testProject, testService)

	// 2. Set Docker image
	t.Log("Step 2: Set image")
	c.call(t, "services.app.updateSourceImage", map[string]string{
		"projectName": testProject,
		"serviceName": testService,
		"image":       testImage,
	})
	t.Logf("  ✓ Image set to '%s'", testImage)

	// 3. Deploy
	t.Log("Step 3: Deploy")
	c.call(t, "services.app.deployService", map[string]string{
		"projectName": testProject,
		"serviceName": testService,
	})
	t.Log("  ✓ Deploy triggered")

	// 4. Create DEFAULT domain
	defaultHost := fmt.Sprintf("%s-%s.%s", testProject, testService, defaultPanelDomain)
	t.Logf("Step 4: Create DEFAULT domain (%s)", defaultHost)
	c.call(t, "domains.createDomain", map[string]any{
		"id":                  "default",
		"https":               true,
		"host":                defaultHost,
		"path":                "/",
		"middlewares":         []string{},
		"certificateResolver": "",
		"wildcard":            false,
		"destinationType":     "service",
		"serviceDestination": map[string]any{
			"protocol":    "http",
			"port":        80,
			"path":        "/",
			"projectName": testProject,
			"serviceName": testService,
		},
	})
	t.Logf("  ✓ Default domain created")

	// 5. Create CUSTOM domain
	customHost := fmt.Sprintf("%s.%s", testService, customBaseDomain)
	t.Logf("Step 5: Create CUSTOM domain (%s)", customHost)
	c.call(t, "domains.createDomain", map[string]any{
		"id":                  "custom",
		"https":               true,
		"host":                customHost,
		"path":                "/",
		"middlewares":         []string{},
		"certificateResolver": "",
		"wildcard":            false,
		"destinationType":     "service",
		"serviceDestination": map[string]any{
			"protocol":    "http",
			"port":        80,
			"path":        "/",
			"projectName": testProject,
			"serviceName": testService,
		},
	})
	t.Logf("  ✓ Custom domain created")

	// 6. Wait for deploy + verify HTTP
	t.Log("Step 6: Verify domains (waiting 12s for deploy)")
	time.Sleep(12 * time.Second)

	for _, host := range []string{defaultHost, customHost} {
		resp, err := http.Get("https://" + host + "/")
		if err != nil {
			t.Fatalf("  ✗ GET %s failed: %v", host, err)
		}
		resp.Body.Close()
		t.Logf("  ✓ %s -> HTTP %d", host, resp.StatusCode)
		if resp.StatusCode != 200 {
			t.Fatalf("  ✗ Expected 200, got %d", resp.StatusCode)
		}
	}

	// 7. List domains
	t.Log("Step 7: List domains")
	domainsResp := c.call(t, "domains.listDomains", map[string]string{
		"projectName": testProject,
		"serviceName": testService,
	})
	domains := domainsResp["json"].([]any)
	t.Logf("  ✓ Found %d domain(s)", len(domains))
	if len(domains) != 2 {
		t.Fatalf("  ✗ Expected 2 domains, got %d", len(domains))
	}

	// 8. Delete domains
	t.Log("Step 8: Delete domains")
	for _, d := range domains {
		dm := d.(map[string]any)
		c.call(t, "domains.deleteDomain", map[string]string{"id": dm["id"].(string)})
		t.Logf("  ✓ Deleted domain: %s", dm["host"])
	}

	// 9. Destroy service
	t.Log("Step 9: Destroy service")
	c.call(t, "services.app.destroyService", map[string]string{
		"projectName": testProject,
		"serviceName": testService,
	})
	t.Log("  ✓ Service destroyed")

	t.Log("")
	t.Log("═══════════════════════════════════════════════════")
	t.Log("  PaaS CAPABILITY TEST PASSED")
	t.Log("  ✓ Create service from Docker image")
	t.Log("  ✓ Deploy container")
	t.Logf("  ✓ Default domain: *.%s", defaultPanelDomain)
	t.Logf("  ✓ Custom domain:  *.%s", customBaseDomain)
	t.Log("  ✓ Both domains routable with HTTPS")
	t.Log("  ✓ Domain lifecycle (create/list/delete)")
	t.Log("  ✓ Service lifecycle (create/deploy/destroy)")
	t.Log("═══════════════════════════════════════════════════")
}
