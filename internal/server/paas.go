package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/igun997/deploy-everything/internal/easypanel"
	pb "github.com/igun997/deploy-everything/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"
)

// requireDeployConfigSupport rejects service types the panel does not expose
// updateDeploy for. Only app services have this route.
func requireDeployConfigSupport(svcType, action string) error {
	if svcType != "app" {
		return status.Errorf(codes.Unimplemented,
			"the panel only exposes services.app.updateDeploy: cannot %s service type %q", action, svcType)
	}
	return nil
}

// PaaSServer implements the gRPC PaaS service
type PaaSServer struct {
	pb.UnimplementedPaaSServer
	ep            *easypanel.Client
	defaultDomain string // e.g. "cv911b.easypanel.host"
	customDomain  string // e.g. "srv-opc.ciptadusa.com"
}

// NewPaaSServer creates a new PaaS gRPC server
func NewPaaSServer(ep *easypanel.Client, defaultDomain, customDomain string) *PaaSServer {
	return &PaaSServer{
		ep:            ep,
		defaultDomain: defaultDomain,
		customDomain:  customDomain,
	}
}

func (s *PaaSServer) DeployContainer(ctx context.Context, req *pb.DeployContainerRequest) (*pb.DeployContainerResponse, error) {
	// 1. Create app service
	err := s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcCreateService), map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("create service: %w", err)
	}

	// 2. Set Docker image
	err = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcUpdateSourceImage), map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
		"image":       req.Image,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("set image: %w", err)
	}

	// 3. Set env if provided
	if len(req.Env) > 0 {
		var envLines []string
		for k, v := range req.Env {
			envLines = append(envLines, fmt.Sprintf("%s=%s", k, v))
		}
		err = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcUpdateEnv), map[string]any{
			"projectName": req.Project,
			"serviceName": req.Service,
			"env":         strings.Join(envLines, "\n"),
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("set env: %w", err)
		}
	}

	// 4. Set resources if provided
	if req.Resources != nil {
		err = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcUpdateResources), map[string]any{
			"projectName": req.Project,
			"serviceName": req.Service,
			"resources": map[string]any{
				"cpuLimit":          req.Resources.CpuLimit,
				"cpuReservation":    req.Resources.CpuReservation,
				"memoryLimit":       req.Resources.MemoryLimit,
				"memoryReservation": req.Resources.MemoryReservation,
			},
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("set resources: %w", err)
		}
	}

	// 5. Deploy
	err = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcDeployService), map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("deploy: %w", err)
	}

	// 6. Create default domain
	port := int32(80)
	if req.Port > 0 {
		port = req.Port
	}
	defaultHost := fmt.Sprintf("%s-%s.%s", req.Project, req.Service, s.defaultDomain)
	err = s.ep.Call(ctx, easypanel.RouteCreateDomain, map[string]any{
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
			"port":        port,
			"path":        "/",
			"projectName": req.Project,
			"serviceName": req.Service,
		},
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("create default domain: %w", err)
	}

	// 7. Create custom domain if requested
	customDomain := ""
	if req.CustomDomain != "" {
		customDomain = req.CustomDomain
		err = s.ep.Call(ctx, easypanel.RouteCreateDomain, map[string]any{
			"id":                  "custom",
			"https":               true,
			"host":                customDomain,
			"path":                "/",
			"middlewares":         []string{},
			"certificateResolver": "",
			"wildcard":            false,
			"destinationType":     "service",
			"serviceDestination": map[string]any{
				"protocol":    "http",
				"port":        port,
				"path":        "/",
				"projectName": req.Project,
				"serviceName": req.Service,
			},
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("create custom domain: %w", err)
		}
	}

	// Domain mutations are saved configuration. Redeploy once after all domain
	// changes so Easypanel regenerates proxy routing for the running app.
	if err := s.redeployService(ctx, "app", req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("apply domains: %w", err)
	}

	// Get deploy URL from inspect
	var inspectResp easypanel.Response[map[string]any]
	_ = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcInspectService), map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &inspectResp)

	deployURL, _ := inspectResp.JSON["deploymentUrl"].(string)

	return &pb.DeployContainerResponse{
		ServiceId:     fmt.Sprintf("%s/%s", req.Project, req.Service),
		DefaultDomain: defaultHost,
		CustomDomain:  customDomain,
		DeployUrl:     deployURL,
		Status:        "deploying",
	}, nil
}

func (s *PaaSServer) DeployCompose(ctx context.Context, req *pb.DeployComposeRequest) (*pb.DeployComposeResponse, error) {
	// Validate and sanitize before creating anything. Invalid YAML or forbidden
	// host networking must not leave an orphaned panel service.
	content, err := sanitizeCompose(req.ComposeContent)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid compose YAML: %v", err)
	}

	// 1. Create compose service
	err = s.ep.Call(ctx, easypanel.ComposeRoute(easypanel.ProcCreateService), map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("create compose: %w", err)
	}

	// 2. Set env if provided
	if len(req.Env) > 0 {
		var envLines []string
		for k, v := range req.Env {
			envLines = append(envLines, fmt.Sprintf("%s=%s", k, v))
		}
		err = s.ep.Call(ctx, easypanel.ComposeRoute(easypanel.ProcUpdateEnv), map[string]any{
			"projectName": req.Project,
			"serviceName": req.Service,
			"env":         strings.Join(envLines, "\n"),
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("set env: %w", err)
		}
	}

	// 3. Set validated compose content (host ports removed, expose kept)
	err = s.ep.Call(ctx, easypanel.ComposeRoute(easypanel.ProcUpdateSourceInline), map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"content":     content,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("set compose: %w", err)
	}

	// 4. Deploy
	err = s.ep.Call(ctx, easypanel.ComposeRoute(easypanel.ProcDeployService), map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("deploy: %w", err)
	}

	// 5. Create domains for each exposed compose service
	var domainMappings []*pb.DomainMapping
	for _, d := range req.Domains {
		port := d.Port
		if port == 0 {
			port = 80
		}

		host := d.CustomDomain
		if host == "" {
			host = fmt.Sprintf("%s-%s-%s.%s", req.Project, req.Service, d.ComposeService, s.defaultDomain)
		}

		err = s.ep.Call(ctx, easypanel.RouteCreateDomain, map[string]any{
			"id":                  fmt.Sprintf("compose-%s", d.ComposeService),
			"https":               true,
			"host":                host,
			"path":                "/",
			"middlewares":         []string{},
			"certificateResolver": "",
			"wildcard":            false,
			"destinationType":     "service",
			"serviceDestination": map[string]any{
				"protocol":       "http",
				"port":           port,
				"path":           "/",
				"projectName":    req.Project,
				"serviceName":    req.Service,
				"composeService": d.ComposeService,
			},
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("create domain for %s: %w", d.ComposeService, err)
		}

		domainMappings = append(domainMappings, &pb.DomainMapping{
			ComposeService: d.ComposeService,
			Domain:         host,
			Port:           port,
		})
	}

	// Easypanel writes compose domain routing into its generated override file
	// during deploy. Domains created after the initial deploy return 502 until
	// the compose stack is deployed again.
	if len(domainMappings) > 0 {
		if err := s.redeployCompose(ctx, req.Project, req.Service); err != nil {
			return nil, fmt.Errorf("apply compose domains: %w", err)
		}
	}

	return &pb.DeployComposeResponse{
		ServiceId: fmt.Sprintf("%s/%s", req.Project, req.Service),
		Domains:   domainMappings,
		Status:    "deploying",
	}, nil
}

// UpdateComposeSource replaces the compose content of a service that already
// exists. DeployCompose cannot do this: it calls createService first, which the
// panel rejects with "Service already exists." before any content is written.
func (s *PaaSServer) UpdateComposeSource(ctx context.Context, req *pb.UpdateComposeSourceRequest) (*pb.UpdateComposeSourceResponse, error) {
	if req.Project == "" || req.Service == "" {
		return nil, status.Error(codes.InvalidArgument, "project and service are required")
	}
	if strings.TrimSpace(req.ComposeContent) == "" {
		return nil, status.Error(codes.InvalidArgument, "composeContent is required")
	}

	// Same gate as DeployCompose: reject invalid YAML and host networking, and
	// drop host-published ports, before anything reaches the panel.
	content, err := sanitizeCompose(req.ComposeContent)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid compose YAML: %v", err)
	}

	err = s.ep.Call(ctx, easypanel.ComposeRoute(easypanel.ProcUpdateSourceInline), map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"content":     content,
	}, nil)
	if err != nil {
		// The panel answers NOT_FOUND both for a missing service and for one that
		// is not a compose service, since each type only sees its own.
		if easypanel.IsNotFound(err) {
			return nil, status.Errorf(codes.NotFound,
				"no compose service %q in project %q: use DeployCompose to create it, and check the service type if it already exists",
				req.Service, req.Project)
		}
		return nil, fmt.Errorf("set compose: %w", err)
	}

	// Stored content only takes effect on deploy. Callers batching several edits
	// can skip it and deploy once at the end.
	if req.SkipDeploy {
		return &pb.UpdateComposeSourceResponse{Deployed: false, Status: "stored"}, nil
	}

	if err := s.redeployCompose(ctx, req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("deploy: %w", err)
	}

	return &pb.UpdateComposeSourceResponse{Deployed: true, Status: "deploying"}, nil
}

func (s *PaaSServer) DestroyService(ctx context.Context, req *pb.DestroyServiceRequest) (*pb.DestroyServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}

	// Delete all domains first
	var domainsResp easypanel.Response[[]map[string]any]
	_ = s.ep.Call(ctx, easypanel.RouteListDomains, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &domainsResp)

	for _, d := range domainsResp.JSON {
		if id, ok := d["id"].(string); ok {
			_ = s.ep.Call(ctx, easypanel.RouteDeleteDomain, map[string]string{"id": id}, nil)
		}
	}

	// Destroy service
	route := easypanel.ServiceRoute(svcType, easypanel.ProcDestroyService)
	err := s.ep.Call(ctx, route, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("destroy: %w", err)
	}

	return &pb.DestroyServiceResponse{Success: true}, nil
}

func (s *PaaSServer) GetServiceStatus(ctx context.Context, req *pb.GetServiceStatusRequest) (*pb.GetServiceStatusResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}

	route := easypanel.ServiceRoute(svcType, easypanel.ProcInspectService)
	var resp easypanel.Response[map[string]any]
	err := s.ep.Call(ctx, route, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &resp)
	if err != nil {
		return nil, err
	}

	data := resp.JSON
	name, _ := data["name"].(string)
	sType, _ := data["type"].(string)
	enabled, _ := data["enabled"].(bool)
	env, _ := data["env"].(string)
	deployURL, _ := data["deploymentUrl"].(string)

	image := ""
	if src, ok := data["source"].(map[string]any); ok {
		image, _ = src["image"].(string)
	}
	if img, ok := data["image"].(string); ok && image == "" {
		image = img
	}

	// Get domains
	var domainsResp easypanel.Response[[]map[string]any]
	_ = s.ep.Call(ctx, easypanel.RouteListDomains, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &domainsResp)

	var domains []string
	for _, d := range domainsResp.JSON {
		if host, ok := d["host"].(string); ok {
			domains = append(domains, host)
		}
	}

	out := &pb.GetServiceStatusResponse{
		Name:      name,
		Type:      sType,
		Enabled:   enabled,
		Image:     image,
		Env:       env,
		Domains:   domains,
		DeployUrl: deployURL,
	}
	if !req.IncludeEnv {
		out.Env = redactEnvValues(env)
	}

	s.attachRuntimeStatus(ctx, req.Project, req.Service, svcType, out)
	return out, nil
}

// attachRuntimeStatus fills the runtime half of GetServiceStatus. The panel's
// inspect routes only return stored configuration, so container state comes
// from projects.getDockerContainers, which already filters to running
// containers for both swarm (app) and compose services.
func (s *PaaSServer) attachRuntimeStatus(ctx context.Context, project, service, svcType string, out *pb.GetServiceStatusResponse) {
	if svcType == "compose" {
		var composeResp easypanel.Response[[]string]
		if err := s.ep.Call(ctx, easypanel.RouteComposeDockerServices, map[string]string{
			"projectName": project,
			"serviceName": service,
		}, &composeResp); err == nil {
			out.ComposeServices = composeResp.JSON
		}
	}

	var containersResp easypanel.Response[[]dockerContainer]
	if err := s.ep.Call(ctx, easypanel.RouteGetDockerContainers, map[string]string{
		"service": project + "_" + service,
	}, &containersResp); err != nil {
		// Status stays unknown rather than failing the whole call: configuration
		// is still useful when the container query is refused.
		out.Status = serviceStatusUnknown
		return
	}

	for _, c := range containersResp.JSON {
		out.Containers = append(out.Containers, c.toProto())
		if out.Image == "" {
			out.Image = c.Image
		}
	}
	out.RunningContainers = int32(len(out.Containers))
	if out.RunningContainers > 0 {
		out.Status = serviceStatusRunning
	} else {
		out.Status = serviceStatusStopped
	}
}

// Service runtime states reported by GetServiceStatus.
const (
	serviceStatusRunning = "running"
	serviceStatusStopped = "stopped"
	serviceStatusUnknown = "unknown"
)

// dockerContainer is the subset of the panel's Docker container payload that
// GetServiceStatus reports. Field names follow the Docker API casing the panel
// passes through verbatim.
type dockerContainer struct {
	ID      string   `json:"Id"`
	Names   []string `json:"Names"`
	Image   string   `json:"Image"`
	State   string   `json:"State"`
	Status  string   `json:"Status"`
	Created int64    `json:"Created"`
}

func (c dockerContainer) toProto() *pb.ContainerStatus {
	name := ""
	if len(c.Names) > 0 {
		// Docker prefixes container names with a slash.
		name = strings.TrimPrefix(c.Names[0], "/")
	}
	return &pb.ContainerStatus{
		Id:      c.ID,
		Name:    name,
		Image:   c.Image,
		State:   c.State,
		Status:  c.Status,
		Created: c.Created,
	}
}

func (s *PaaSServer) ListServices(ctx context.Context, req *pb.ListServicesRequest) (*pb.ListServicesResponse, error) {
	var resp easypanel.Response[struct {
		Project  map[string]any   `json:"project"`
		Services []map[string]any `json:"services"`
	}]
	err := s.ep.Call(ctx, easypanel.RouteInspectProject, map[string]string{
		"projectName": req.Project,
	}, &resp)
	if err != nil {
		return nil, err
	}

	var services []*pb.ServiceInfo
	for _, svc := range resp.JSON.Services {
		name, _ := svc["name"].(string)
		sType, _ := svc["type"].(string)
		enabled, _ := svc["enabled"].(bool)
		image, _ := svc["image"].(string)

		services = append(services, &pb.ServiceInfo{
			Name:    name,
			Type:    sType,
			Enabled: enabled,
			Image:   image,
		})
	}

	return &pb.ListServicesResponse{Services: services}, nil
}

// redeployService applies saved env, source and domain configuration. Easypanel
// update mutations persist config but do not regenerate the running deployment.
func (s *PaaSServer) redeployService(ctx context.Context, svcType, project, service string) error {
	if svcType == "" {
		svcType = "app"
	}
	if svcType != "app" && svcType != "compose" {
		return nil // These service types do not expose deployService.
	}
	return s.ep.Call(ctx, easypanel.ServiceRoute(svcType, easypanel.ProcDeployService), map[string]string{
		"projectName": project,
		"serviceName": service,
	}, nil)
}

func (s *PaaSServer) redeployCompose(ctx context.Context, project, service string) error {
	return s.redeployService(ctx, "compose", project, service)
}

func (s *PaaSServer) AddDomain(ctx context.Context, req *pb.AddDomainRequest) (*pb.AddDomainResponse, error) {
	port := req.Port
	if port == 0 {
		port = 80
	}

	dest := map[string]any{
		"protocol":    "http",
		"port":        port,
		"path":        "/",
		"projectName": req.Project,
		"serviceName": req.Service,
	}
	if req.ComposeService != "" {
		dest["composeService"] = req.ComposeService
	}

	err := s.ep.Call(ctx, easypanel.RouteCreateDomain, map[string]any{
		"id":                  req.Host,
		"https":               req.Https,
		"host":                req.Host,
		"path":                "/",
		"middlewares":         []string{},
		"certificateResolver": "",
		"wildcard":            false,
		"destinationType":     "service",
		"serviceDestination":  dest,
	}, nil)
	if err != nil {
		return nil, err
	}

	svcType := req.ServiceType
	if svcType == "" && req.ComposeService != "" {
		svcType = "compose"
	}
	if err := s.redeployService(ctx, svcType, req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("apply domain: %w", err)
	}

	// Get actual ID from list
	var domainsResp easypanel.Response[[]map[string]any]
	_ = s.ep.Call(ctx, easypanel.RouteListDomains, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &domainsResp)

	domainID := ""
	for _, d := range domainsResp.JSON {
		if host, _ := d["host"].(string); host == req.Host {
			domainID, _ = d["id"].(string)
			break
		}
	}

	return &pb.AddDomainResponse{
		DomainId: domainID,
		Host:     req.Host,
	}, nil
}

func (s *PaaSServer) RemoveDomain(ctx context.Context, req *pb.RemoveDomainRequest) (*pb.RemoveDomainResponse, error) {
	// Always resolve the authoritative destination before deletion. This keeps
	// legacy domain_id-only clients working and prevents stale caller-supplied
	// type/project data from redeploying the wrong service.
	var all easypanel.Response[[]map[string]any]
	if err := s.ep.Call(ctx, easypanel.RouteListDomains, map[string]string{}, &all); err != nil {
		return nil, fmt.Errorf("resolve domain target: %w", err)
	}
	project, service, svcType, found, err := resolveDomainTarget(
		all.JSON, req.DomainId, req.Project, req.Service, req.ServiceType,
	)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// If the domain is already absent, this may be a retry after a partial
	// success. Skip deletion and retry only the deployment, making the RPC
	// idempotent when caller supplies target context.
	if found {
		if err := s.ep.Call(ctx, easypanel.RouteDeleteDomain, map[string]string{"id": req.DomainId}, nil); err != nil {
			return nil, err
		}
	}

	// Deletion is already persisted. Retry once for transient deploy failures;
	// if both attempts fail, report explicit partial success so operators know
	// to run deployService manually rather than retrying domain deletion.
	var deployErr error
	for attempt := 0; attempt < 2; attempt++ {
		deployErr = s.redeployService(ctx, svcType, project, service)
		if deployErr == nil {
			return &pb.RemoveDomainResponse{Success: true}, nil
		}
		if attempt == 0 {
			select {
			case <-ctx.Done():
				return nil, status.Errorf(codes.Aborted,
					"domain was deleted, but routing redeploy was canceled: %v; manually deploy %s/%s", ctx.Err(), project, service)
			case <-time.After(time.Second):
			}
		}
	}
	return nil, status.Errorf(codes.Aborted,
		"domain was deleted, but routing redeploy failed after 2 attempts: %v; manually deploy %s/%s", deployErr, project, service)
}

func resolveDomainTarget(domains []map[string]any, domainID, requestedProject, requestedService, requestedType string) (project, service, svcType string, found bool, err error) {
	project, service, svcType = domainTarget(domains, domainID)
	found = project != "" && service != ""
	if found {
		if requestedProject != "" && requestedProject != project {
			return "", "", "", false, fmt.Errorf("domain belongs to project %q, not %q", project, requestedProject)
		}
		if requestedService != "" && requestedService != service {
			return "", "", "", false, fmt.Errorf("domain belongs to service %q, not %q", service, requestedService)
		}
		if requestedType != "" && requestedType != svcType {
			return "", "", "", false, fmt.Errorf("domain belongs to service type %q, not %q", svcType, requestedType)
		}
		return project, service, svcType, true, nil
	}

	// Domain already absent: caller context permits idempotent redeploy retry.
	if requestedProject == "" || requestedService == "" {
		return "", "", "", false, fmt.Errorf("domain target could not be resolved; project and service are required for an already-deleted domain")
	}
	if requestedType == "" {
		requestedType = "app"
	}
	if requestedType != "app" && requestedType != "compose" {
		return "", "", "", false, fmt.Errorf("unsupported domain service type %q", requestedType)
	}
	return requestedProject, requestedService, requestedType, false, nil
}

func domainTarget(domains []map[string]any, domainID string) (project, service, svcType string) {
	for _, domain := range domains {
		id, _ := domain["id"].(string)
		if id != domainID {
			continue
		}
		destination, _ := domain["serviceDestination"].(map[string]any)
		project, _ = destination["projectName"].(string)
		service, _ = destination["serviceName"].(string)
		if composeService, _ := destination["composeService"].(string); composeService != "" {
			svcType = "compose"
		} else {
			svcType = "app"
		}
		return project, service, svcType
	}
	return "", "", ""
}

func (s *PaaSServer) ListDomains(ctx context.Context, req *pb.ListDomainsRequest) (*pb.ListDomainsResponse, error) {
	var resp easypanel.Response[[]map[string]any]
	err := s.ep.Call(ctx, easypanel.RouteListDomains, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &resp)
	if err != nil {
		return nil, err
	}

	var domains []*pb.DomainInfo
	for _, d := range resp.JSON {
		id, _ := d["id"].(string)
		host, _ := d["host"].(string)
		https, _ := d["https"].(bool)
		path, _ := d["path"].(string)

		var port int32
		var composeService string
		if dest, ok := d["serviceDestination"].(map[string]any); ok {
			if p, ok := dest["port"].(float64); ok {
				port = int32(p)
			}
			composeService, _ = dest["composeService"].(string)
		}

		domains = append(domains, &pb.DomainInfo{
			Id:             id,
			Host:           host,
			Https:          https,
			Path:           path,
			Port:           port,
			ComposeService: composeService,
		})
	}

	return &pb.ListDomainsResponse{Domains: domains}, nil
}

func (s *PaaSServer) UpdateEnv(ctx context.Context, req *pb.UpdateEnvRequest) (*pb.UpdateEnvResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}

	var envLines []string
	for k, v := range req.Env {
		envLines = append(envLines, fmt.Sprintf("%s=%s", k, v))
	}

	route := easypanel.ServiceRoute(svcType, easypanel.ProcUpdateEnv)
	err := s.ep.Call(ctx, route, map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"env":         strings.Join(envLines, "\n"),
	}, nil)
	if err != nil {
		return nil, err
	}
	if err := s.redeployService(ctx, svcType, req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("apply env: %w", err)
	}

	return &pb.UpdateEnvResponse{Success: true}, nil
}

func (s *PaaSServer) RestartService(ctx context.Context, req *pb.RestartServiceRequest) (*pb.RestartServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := easypanel.ServiceRoute(svcType, easypanel.ProcRestartService)
	err := s.ep.Call(ctx, route, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &pb.RestartServiceResponse{Success: true}, nil
}

func (s *PaaSServer) StopService(ctx context.Context, req *pb.StopServiceRequest) (*pb.StopServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := easypanel.ServiceRoute(svcType, easypanel.ProcStopService)
	err := s.ep.Call(ctx, route, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &pb.StopServiceResponse{Success: true}, nil
}

func (s *PaaSServer) StartService(ctx context.Context, req *pb.StartServiceRequest) (*pb.StartServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := easypanel.ServiceRoute(svcType, easypanel.ProcStartService)
	err := s.ep.Call(ctx, route, map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &pb.StartServiceResponse{Success: true}, nil
}

func (s *PaaSServer) GetLogs(ctx context.Context, req *pb.GetLogsRequest) (*pb.GetLogsResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = defaultLogLimit
	}
	if limit > maxLogLimit {
		limit = maxLogLimit
	}

	if req.Stream != "" && !validLogStreams[req.Stream] {
		return nil, status.Errorf(codes.InvalidArgument,
			"stream must be stdout or stderr, got %q", req.Stream)
	}

	// The panel serves logs only from its Loki deployment, which exists solely
	// when log aggregation is enabled. Checking first turns the panel's opaque
	// "fetch failed" into an actionable error.
	if settings, err := s.ep.LogAggregation(ctx); err == nil && (settings == nil || !settings.Enabled) {
		// Drop the cached result so enabling aggregation in the panel takes effect
		// on the next call rather than after the cache TTL.
		s.ep.InvalidateLogAggregation()
		return nil, status.Error(codes.FailedPrecondition, logAggregationDisabledMsg)
	}

	input := map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"limit":       limit,
	}
	if req.Stream != "" {
		input["stream"] = req.Stream
	}
	if len(req.Levels) > 0 {
		input["levels"] = req.Levels
	}
	if req.Search != "" {
		input["search"] = req.Search
	}
	if req.Start != "" {
		input["start"] = req.Start
	}
	if req.End != "" {
		input["end"] = req.End
	}

	// Compose stacks are served by a dedicated route; the app route only knows
	// about single-container services.
	route := easypanel.RouteQueryServiceLogs
	if svcType == "compose" {
		route = easypanel.RouteQueryComposeLogs
		if req.ComposeService != "" {
			input["composeInternalService"] = req.ComposeService
		}
	}

	var resp easypanel.Response[lokiLogs]
	if err := s.ep.Call(ctx, route, input, &resp); err != nil {
		if easypanel.IsLogStoreUnreachable(err) {
			return nil, status.Errorf(codes.FailedPrecondition,
				"panel could not reach its log store: %v. %s", err, logStoreUnreachableHint)
		}
		return nil, fmt.Errorf("query logs: %w", err)
	}

	entries := flattenLogs(resp.JSON)
	return &pb.GetLogsResponse{
		Logs:    joinLogLines(entries),
		Entries: entries,
	}, nil
}

// logAggregationDisabledMsg explains the only supported way to make GetLogs
// work: the panel has no log source other than its own Loki service.
const logAggregationDisabledMsg = "panel log aggregation is disabled, so Loki is not deployed and the panel has no log source. " +
	"Enable it in the Easypanel UI under Settings -> Logs (requires a license with advanced monitoring), " +
	"then retry GetLogs."

const logStoreUnreachableHint = "Log aggregation is enabled but easypanel-loki is not answering; " +
	"check the easypanel-loki and easypanel-promtail services on the host."

func (s *PaaSServer) ScaleService(ctx context.Context, req *pb.ScaleServiceRequest) (*pb.ScaleServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	if err := requireDeployConfigSupport(svcType, "scale"); err != nil {
		return nil, err
	}
	deploy, err := s.currentAppDeploy(ctx, req.Project, req.Service)
	if err != nil {
		return nil, fmt.Errorf("inspect deploy config: %w", err)
	}
	deploy["replicas"] = req.Replicas
	err = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcUpdateDeploy), map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"deploy":      deploy,
	}, nil)
	if err != nil {
		return nil, err
	}
	if err := s.redeployService(ctx, svcType, req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("apply scale: %w", err)
	}
	return &pb.ScaleServiceResponse{Success: true}, nil
}

func (s *PaaSServer) UpdateResources(ctx context.Context, req *pb.UpdateResourcesRequest) (*pb.UpdateResourcesResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	if svcType == "compose" {
		return nil, status.Errorf(codes.Unimplemented,
			"the panel has no services.compose.updateResources route: set resource limits per service inside the compose file instead")
	}
	if req.Resources == nil {
		return nil, status.Error(codes.InvalidArgument, "resources are required")
	}
	route := easypanel.ServiceRoute(svcType, easypanel.ProcUpdateResources)
	err := s.ep.Call(ctx, route, map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"resources": map[string]any{
			"cpuLimit":          req.Resources.CpuLimit,
			"cpuReservation":    req.Resources.CpuReservation,
			"memoryLimit":       req.Resources.MemoryLimit,
			"memoryReservation": req.Resources.MemoryReservation,
		},
	}, nil)
	if err != nil {
		return nil, err
	}
	// App resource settings are saved until deploy; database/WordPress resource
	// routes restart themselves according to the panel API.
	if err := s.redeployService(ctx, svcType, req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("apply resources: %w", err)
	}
	return &pb.UpdateResourcesResponse{Success: true}, nil
}

func (s *PaaSServer) UpdateDeploy(ctx context.Context, req *pb.UpdateDeployRequest) (*pb.UpdateDeployResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	if err := requireDeployConfigSupport(svcType, "update deploy config for"); err != nil {
		return nil, err
	}
	deploy, err := s.currentAppDeploy(ctx, req.Project, req.Service)
	if err != nil {
		return nil, fmt.Errorf("inspect deploy config: %w", err)
	}
	deploy["replicas"] = req.Replicas
	deploy["zeroDowntime"] = req.ZeroDowntime
	if req.Command != "" {
		deploy["command"] = req.Command
	} else {
		deploy["command"] = nil
	}

	err = s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcUpdateDeploy), map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"deploy":      deploy,
	}, nil)
	if err != nil {
		return nil, err
	}
	if err := s.redeployService(ctx, svcType, req.Project, req.Service); err != nil {
		return nil, fmt.Errorf("apply deploy config: %w", err)
	}
	return &pb.UpdateDeployResponse{Success: true}, nil
}

// currentAppDeploy fetches the full replace-style deploy object. updateDeploy
// is not a patch endpoint, so callers must merge changes to avoid resetting
// command, capabilities, sysctls and other settings.
func (s *PaaSServer) currentAppDeploy(ctx context.Context, project, service string) (map[string]any, error) {
	var inspect easypanel.Response[map[string]any]
	if err := s.ep.Call(ctx, easypanel.AppRoute(easypanel.ProcInspectService), map[string]string{
		"projectName": project,
		"serviceName": service,
	}, &inspect); err != nil {
		return nil, err
	}
	deploy, _ := inspect.JSON["deploy"].(map[string]any)
	if deploy == nil {
		deploy = map[string]any{}
	}
	return deploy, nil
}

// sanitizeCompose removes host-published ports structurally while preserving
// `expose`. Parsing YAML prevents quoted keys, inline mappings and long-form
// port syntax from bypassing a text-prefix filter.
func sanitizeCompose(content string) (string, error) {
	var compose map[string]any
	if err := yaml.Unmarshal([]byte(content), &compose); err != nil {
		return "", err
	}
	services, ok := compose["services"].(map[string]any)
	if !ok {
		return "", fmt.Errorf("top-level services mapping is required")
	}
	for name, raw := range services {
		service, ok := raw.(map[string]any)
		if !ok {
			return "", fmt.Errorf("service %q must be a mapping", name)
		}
		if mode, _ := service["network_mode"].(string); mode == "host" {
			return "", fmt.Errorf("service %q: network_mode host is not allowed", name)
		}
		delete(service, "ports")
	}
	out, err := yaml.Marshal(compose)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
