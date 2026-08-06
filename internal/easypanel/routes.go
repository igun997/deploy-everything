package easypanel

import "fmt"

// Panel routes used by this project, as `<router>.<procedure>` paths under
// /api/trpc/. They are listed here so the supported-version compatibility test
// can assert every route still exists in each pinned panel release.
const (
	RouteInspectProject        = "projects.inspectProject"
	RouteGetDockerContainers   = "projects.getDockerContainers"
	RouteListDomains           = "domains.listDomains"
	RouteCreateDomain          = "domains.createDomain"
	RouteDeleteDomain          = "domains.deleteDomain"
	RouteLogsGetSettings       = "logs.getSettings"
	RouteQueryServiceLogs      = "logs.queryServiceLogs"
	RouteQueryComposeLogs      = "logs.queryComposeServiceLogs"
	RouteComposeDockerServices = "services.compose.getDockerServices"
)

// ServiceTypes are the panel service routers this project drives. The panel
// exposes one router per service type and their procedure sets differ, so
// per-type routes are built with ServiceRoute.
var ServiceTypes = []string{"app", "compose"}

// Per-type procedure names. Not every service router exposes all of them;
// appOnlyProcedures records the ones that only exist under services.app.
const (
	ProcCreateService      = "createService"
	ProcDeployService      = "deployService"
	ProcDestroyService     = "destroyService"
	ProcInspectService     = "inspectService"
	ProcRestartService     = "restartService"
	ProcStartService       = "startService"
	ProcStopService        = "stopService"
	ProcUpdateEnv          = "updateEnv"
	ProcUpdateDeploy       = "updateDeploy"
	ProcUpdateResources    = "updateResources"
	ProcUpdateSourceImage  = "updateSourceImage"
	ProcUpdateSourceInline = "updateSourceInline"
)

// ServiceRoute builds `services.<type>.<procedure>`.
func ServiceRoute(svcType, procedure string) string {
	return fmt.Sprintf("services.%s.%s", svcType, procedure)
}

// AppRoute builds a route on the app service router.
func AppRoute(procedure string) string { return ServiceRoute("app", procedure) }

// ComposeRoute builds a route on the compose service router.
func ComposeRoute(procedure string) string { return ServiceRoute("compose", procedure) }

// sharedServiceProcedures exist under every service router this project uses.
var sharedServiceProcedures = []string{
	ProcCreateService,
	ProcDeployService,
	ProcDestroyService,
	ProcInspectService,
	ProcRestartService,
	ProcStartService,
	ProcStopService,
	ProcUpdateEnv,
}

// typeOnlyProcedures are procedures exposed by a single service router.
var typeOnlyProcedures = map[string][]string{
	"app":     {ProcUpdateDeploy, ProcUpdateResources, ProcUpdateSourceImage},
	"compose": {ProcUpdateSourceInline},
}

// RequiredRoutes lists every panel route this project can call. The
// compatibility test asserts all of them exist in each supported panel release.
func RequiredRoutes() []string {
	routes := []string{
		RouteInspectProject,
		RouteGetDockerContainers,
		RouteListDomains,
		RouteCreateDomain,
		RouteDeleteDomain,
		RouteLogsGetSettings,
		RouteQueryServiceLogs,
		RouteQueryComposeLogs,
		RouteComposeDockerServices,
	}
	for _, svcType := range ServiceTypes {
		for _, proc := range sharedServiceProcedures {
			routes = append(routes, ServiceRoute(svcType, proc))
		}
		for _, proc := range typeOnlyProcedures[svcType] {
			routes = append(routes, ServiceRoute(svcType, proc))
		}
	}
	return routes
}
