package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/igun997/deploy-everything/internal/easypanel"
	pb "github.com/igun997/deploy-everything/proto"
)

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
	err := s.ep.Call(ctx, "services.app.createService", map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("create service: %w", err)
	}

	// 2. Set Docker image
	err = s.ep.Call(ctx, "services.app.updateSourceImage", map[string]string{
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
		err = s.ep.Call(ctx, "services.app.updateEnv", map[string]any{
			"projectName": req.Project,
			"serviceName": req.Service,
			"env":         strings.Join(envLines, "\n"),
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("set env: %w", err)
		}
	}

	// 4. Set resources if provided
	if req.Resources != nil && (req.Resources.CpuLimit > 0 || req.Resources.MemoryLimit > 0) {
		err = s.ep.Call(ctx, "services.app.updateResources", map[string]any{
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
	err = s.ep.Call(ctx, "services.app.deployService", map[string]string{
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
	err = s.ep.Call(ctx, "domains.createDomain", map[string]any{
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
		err = s.ep.Call(ctx, "domains.createDomain", map[string]any{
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

	// Get deploy URL from inspect
	var inspectResp easypanel.Response[map[string]any]
	_ = s.ep.Call(ctx, "services.app.inspectService", map[string]string{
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
	// 1. Create compose service
	err := s.ep.Call(ctx, "services.compose.createService", map[string]string{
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
		err = s.ep.Call(ctx, "services.compose.updateEnv", map[string]any{
			"projectName": req.Project,
			"serviceName": req.Service,
			"env":         strings.Join(envLines, "\n"),
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("set env: %w", err)
		}
	}

	// 3. Set compose content (sanitize: remove ports, keep expose)
	content := sanitizeCompose(req.ComposeContent)
	err = s.ep.Call(ctx, "services.compose.updateSourceInline", map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"composeFile": "docker-compose.yml",
		"content":     content,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("set compose: %w", err)
	}

	// 4. Deploy
	err = s.ep.Call(ctx, "services.compose.deployService", map[string]string{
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

		err = s.ep.Call(ctx, "domains.createDomain", map[string]any{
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

	return &pb.DeployComposeResponse{
		ServiceId: fmt.Sprintf("%s/%s", req.Project, req.Service),
		Domains:   domainMappings,
		Status:    "deploying",
	}, nil
}

func (s *PaaSServer) DestroyService(ctx context.Context, req *pb.DestroyServiceRequest) (*pb.DestroyServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}

	// Delete all domains first
	var domainsResp easypanel.Response[[]map[string]any]
	_ = s.ep.Call(ctx, "domains.listDomains", map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &domainsResp)

	for _, d := range domainsResp.JSON {
		if id, ok := d["id"].(string); ok {
			_ = s.ep.Call(ctx, "domains.deleteDomain", map[string]string{"id": id}, nil)
		}
	}

	// Destroy service
	route := fmt.Sprintf("services.%s.destroyService", svcType)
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

	route := fmt.Sprintf("services.%s.inspectService", svcType)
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
	_ = s.ep.Call(ctx, "domains.listDomains", map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &domainsResp)

	var domains []string
	for _, d := range domainsResp.JSON {
		if host, ok := d["host"].(string); ok {
			domains = append(domains, host)
		}
	}

	return &pb.GetServiceStatusResponse{
		Name:      name,
		Type:      sType,
		Enabled:   enabled,
		Image:     image,
		Env:       env,
		Domains:   domains,
		DeployUrl: deployURL,
	}, nil
}

func (s *PaaSServer) ListServices(ctx context.Context, req *pb.ListServicesRequest) (*pb.ListServicesResponse, error) {
	var resp easypanel.Response[struct {
		Project  map[string]any   `json:"project"`
		Services []map[string]any `json:"services"`
	}]
	err := s.ep.Call(ctx, "projects.inspectProject", map[string]string{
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

	err := s.ep.Call(ctx, "domains.createDomain", map[string]any{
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

	// Get actual ID from list
	var domainsResp easypanel.Response[[]map[string]any]
	_ = s.ep.Call(ctx, "domains.listDomains", map[string]string{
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
	err := s.ep.Call(ctx, "domains.deleteDomain", map[string]string{"id": req.DomainId}, nil)
	if err != nil {
		return nil, err
	}
	return &pb.RemoveDomainResponse{Success: true}, nil
}

func (s *PaaSServer) ListDomains(ctx context.Context, req *pb.ListDomainsRequest) (*pb.ListDomainsResponse, error) {
	var resp easypanel.Response[[]map[string]any]
	err := s.ep.Call(ctx, "domains.listDomains", map[string]string{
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

	route := fmt.Sprintf("services.%s.updateEnv", svcType)
	err := s.ep.Call(ctx, route, map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"env":         strings.Join(envLines, "\n"),
	}, nil)
	if err != nil {
		return nil, err
	}

	return &pb.UpdateEnvResponse{Success: true}, nil
}

func (s *PaaSServer) RestartService(ctx context.Context, req *pb.RestartServiceRequest) (*pb.RestartServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := fmt.Sprintf("services.%s.restartService", svcType)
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
	route := fmt.Sprintf("services.%s.stopService", svcType)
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
	route := fmt.Sprintf("services.%s.startService", svcType)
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
	var resp easypanel.Response[string]
	err := s.ep.Call(ctx, "logs.getServiceLogs", map[string]string{
		"projectName": req.Project,
		"serviceName": req.Service,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &pb.GetLogsResponse{Logs: resp.JSON}, nil
}

func (s *PaaSServer) ScaleService(ctx context.Context, req *pb.ScaleServiceRequest) (*pb.ScaleServiceResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := fmt.Sprintf("services.%s.updateDeploy", svcType)
	err := s.ep.Call(ctx, route, map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"replicas":    req.Replicas,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &pb.ScaleServiceResponse{Success: true}, nil
}

func (s *PaaSServer) UpdateResources(ctx context.Context, req *pb.UpdateResourcesRequest) (*pb.UpdateResourcesResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := fmt.Sprintf("services.%s.updateResources", svcType)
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
	return &pb.UpdateResourcesResponse{Success: true}, nil
}

func (s *PaaSServer) UpdateDeploy(ctx context.Context, req *pb.UpdateDeployRequest) (*pb.UpdateDeployResponse, error) {
	svcType := req.ServiceType
	if svcType == "" {
		svcType = "app"
	}
	route := fmt.Sprintf("services.%s.updateDeploy", svcType)

	deploy := map[string]any{
		"replicas":     req.Replicas,
		"zeroDowntime": req.ZeroDowntime,
	}
	if req.Command != "" {
		deploy["command"] = req.Command
	} else {
		deploy["command"] = nil
	}

	err := s.ep.Call(ctx, route, map[string]any{
		"projectName": req.Project,
		"serviceName": req.Service,
		"deploy":      deploy,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateDeployResponse{Success: true}, nil
}

// sanitizeCompose strips "ports:" from compose content, keeps "expose:"
func sanitizeCompose(content string) string {
	lines := strings.Split(content, "\n")
	var result []string
	skipPorts := false
	portsIndent := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect "ports:" section
		if strings.HasPrefix(trimmed, "ports:") {
			skipPorts = true
			portsIndent = len(line) - len(strings.TrimLeft(line, " "))
			continue
		}

		// If in ports section, skip items until dedent
		if skipPorts {
			currentIndent := len(line) - len(strings.TrimLeft(line, " "))
			if trimmed == "" || currentIndent > portsIndent {
				continue
			}
			skipPorts = false
		}

		result = append(result, line)
	}

	return strings.Join(result, "\n")
}
