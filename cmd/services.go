package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// isDatabaseType reports whether the panel exposes database-only routes
// (exposeService, enableService, updateCredentials) for this service type.
func isDatabaseType(svcType string) bool {
	switch svcType {
	case "mysql", "mariadb", "postgres", "mongo", "redis":
		return true
	}
	return false
}

func init() {
	rootCmd.AddCommand(servicesCmd)
}

var servicesCmd = &cobra.Command{
	Use:   "services",
	Short: "Manage services (app|mysql|mariadb|postgres|mongo|redis|compose|wordpress|box)",
}

func init() {
	servicesCmd.AddCommand(servicesCreateCmd)
	servicesCmd.AddCommand(servicesInspectCmd)
	servicesCmd.AddCommand(servicesDestroyCmd)
	servicesCmd.AddCommand(servicesDeployCmd)
	servicesCmd.AddCommand(servicesStartCmd)
	servicesCmd.AddCommand(servicesStopCmd)
	servicesCmd.AddCommand(servicesRestartCmd)
	servicesCmd.AddCommand(servicesDisableCmd)
	servicesCmd.AddCommand(servicesEnableCmd)
	servicesCmd.AddCommand(servicesExposeCmd)
	servicesCmd.AddCommand(servicesSetImageCmd)
	servicesCmd.AddCommand(servicesSetEnvCmd)
	servicesCmd.AddCommand(servicesSetGitCmd)
	servicesCmd.AddCommand(servicesSetGithubCmd)
	servicesCmd.AddCommand(servicesSetDockerfileCmd)
	servicesCmd.AddCommand(servicesSetBuildCmd)
	servicesCmd.AddCommand(servicesUpdateRedirectsCmd)
	servicesCmd.AddCommand(servicesUpdateBasicAuthCmd)
	servicesCmd.AddCommand(servicesUpdateResourcesCmd)
	servicesCmd.AddCommand(servicesUpdateDeployCmd)
	servicesCmd.AddCommand(servicesUpdateMaintenanceCmd)
	servicesCmd.AddCommand(servicesRefreshTokenCmd)
	servicesCmd.AddCommand(servicesLogsCmd)
	// Compose-specific
	servicesCmd.AddCommand(servicesSetSourceInlineCmd)
	servicesCmd.AddCommand(servicesSetSourceGitComposeCmd)

	// Panel schema requires `path` on both git source routes; default to repo root.
	servicesSetGitCmd.Flags().String("path", "/", "Path inside the repo to build from")
	servicesSetGitCmd.Flags().Bool("auto-deploy", true, "Redeploy on push")
	servicesSetGithubCmd.Flags().String("path", "/", "Path inside the repo to build from")
	servicesSetGithubCmd.Flags().Bool("auto-deploy", true, "Redeploy on push")
	// Panel schema requires `rootPath` on the compose git source route.
	servicesSetSourceGitComposeCmd.Flags().String("root-path", "/", "Path inside the repo holding the compose file")
	servicesSetSourceGitComposeCmd.Flags().Bool("auto-deploy", true, "Redeploy on push")
	servicesLogsCmd.Flags().String("type", "app", "Service type: app or compose")
	servicesLogsCmd.Flags().String("compose-service", "", "Restrict compose logs to one internal compose service")
	servicesLogsCmd.Flags().Int("limit", 200, "Max log lines")
}

func svcSelect(args []string) map[string]string {
	return map[string]string{
		"projectName": args[0],
		"serviceName": args[1],
	}
}

// redeployAfterConfig applies saved env/source/domain changes. Easypanel update
// routes only persist config; deployService regenerates runtime configuration.
func redeployAfterConfig(c *panelClient, project, service, svcType string) error {
	if svcType != "app" && svcType != "compose" {
		return nil
	}
	route := fmt.Sprintf("/api/trpc/services.%s.deployService", svcType)
	return c.call(context.Background(), route, map[string]string{
		"projectName": project,
		"serviceName": service,
	}, nil)
}

func currentAppDeploy(c *panelClient, project, service string) (map[string]any, error) {
	var inspect TRPCResponse[map[string]any]
	if err := c.call(context.Background(), "/api/trpc/services.app.inspectService", map[string]string{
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

var servicesCreateCmd = &cobra.Command{
	Use:   "create [project] [service] [type]",
	Short: "Create service (app|mysql|mariadb|postgres|mongo|redis|compose|wordpress|box)",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.createService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Created: %s/%s (%s)\n", args[0], args[1], args[2])
		return nil
	},
}

var servicesInspectCmd = &cobra.Command{
	Use:   "inspect [project] [service] [type]",
	Short: "Inspect a service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.inspectService", args[2])
		var resp TRPCResponse[map[string]any]
		err := c.call(context.Background(), route, svcSelect(args), &resp)
		if err != nil {
			return err
		}
		printJSON(resp.JSON)
		return nil
	},
}

var servicesDestroyCmd = &cobra.Command{
	Use:   "destroy [project] [service] [type]",
	Short: "Destroy a service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.destroyService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Destroyed: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesDeployCmd = &cobra.Command{
	Use:   "deploy [project] [service] [type]",
	Short: "Deploy a service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.deployService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Deployed: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesStartCmd = &cobra.Command{
	Use:   "start [project] [service] [type]",
	Short: "Start a service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.startService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Started: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesStopCmd = &cobra.Command{
	Use:   "stop [project] [service] [type]",
	Short: "Stop a service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.stopService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Stopped: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesRestartCmd = &cobra.Command{
	Use:   "restart [project] [service] [type]",
	Short: "Restart a service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.restartService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Restarted: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesDisableCmd = &cobra.Command{
	Use:   "disable [project] [service] [type]",
	Short: "Disable a database service (mysql|mariadb|postgres|mongo|redis)",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.disableService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Disabled: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesEnableCmd = &cobra.Command{
	Use:   "enable [project] [service] [type]",
	Short: "Enable a database service (mysql|mariadb|postgres|mongo|redis)",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.enableService", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Enabled: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesExposeCmd = &cobra.Command{
	Use:   "expose [project] [service] [type] [port]",
	Short: "Expose a database service port (mysql|mariadb|postgres|mongo|redis)",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		// Only database service types have an exposeService route. app/compose
		// return "Not found" from the panel, so fail with a usable message.
		if !isDatabaseType(args[2]) {
			return fmt.Errorf("expose is only supported for database types (mysql|mariadb|postgres|mongo|redis), got %q", args[2])
		}
		route := fmt.Sprintf("/api/trpc/services.%s.exposeService", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"exposedPort": mustInt(args[3]),
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Exposed: %s/%s on port %s\n", args[0], args[1], args[3])
		return nil
	},
}

var servicesSetImageCmd = &cobra.Command{
	Use:   "set-image [project] [service] [image]",
	Short: "Set Docker image (app type)",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{
			"projectName": args[0],
			"serviceName": args[1],
			"image":       args[2],
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateSourceImage", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], "app"); err != nil {
			return fmt.Errorf("apply image: %w", err)
		}
		fmt.Printf("Image set and deployed: %s/%s -> %s\n", args[0], args[1], args[2])
		return nil
	},
}

var servicesSetEnvCmd = &cobra.Command{
	Use:   "set-env [project] [service] [type] [KEY=VAL ...]",
	Short: "Set environment variables",
	Args:  cobra.MinimumNArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		env := strings.Join(args[3:], "\n")
		route := fmt.Sprintf("/api/trpc/services.%s.updateEnv", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"env":         env,
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], args[2]); err != nil {
			return fmt.Errorf("apply env: %w", err)
		}
		if args[2] == "app" || args[2] == "compose" {
			fmt.Printf("Env updated and deployed: %s/%s\n", args[0], args[1])
		} else {
			fmt.Printf("Env updated: %s/%s\n", args[0], args[1])
		}
		return nil
	},
}

var servicesSetGitCmd = &cobra.Command{
	Use:   "set-git [project] [service] [repo] [ref]",
	Short: "Set Git source for app service",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		path, _ := cmd.Flags().GetString("path")
		autoDeploy, _ := cmd.Flags().GetBool("auto-deploy")
		// Panel schema requires repo, ref and path; "branch" is not a field.
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"repo":        args[2],
			"ref":         args[3],
			"path":        path,
			"autoDeploy":  autoDeploy,
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateSourceGit", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], "app"); err != nil {
			return fmt.Errorf("apply git source: %w", err)
		}
		fmt.Printf("Git source set and deployed: %s/%s -> %s@%s (path %s)\n", args[0], args[1], args[2], args[3], path)
		return nil
	},
}

var servicesSetGithubCmd = &cobra.Command{
	Use:   "set-github [project] [service] [owner] [repo] [ref]",
	Short: "Set GitHub source for app service",
	Args:  cobra.ExactArgs(5),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		path, _ := cmd.Flags().GetString("path")
		autoDeploy, _ := cmd.Flags().GetBool("auto-deploy")
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"owner":       args[2],
			"repo":        args[3],
			"ref":         args[4],
			"path":        path,
			"autoDeploy":  autoDeploy,
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateSourceGithub", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], "app"); err != nil {
			return fmt.Errorf("apply GitHub source: %w", err)
		}
		fmt.Printf("GitHub source set and deployed: %s/%s -> %s/%s@%s (path %s)\n", args[0], args[1], args[2], args[3], args[4], path)
		return nil
	},
}

var servicesSetDockerfileCmd = &cobra.Command{
	Use:   "set-dockerfile [project] [service] [dockerfile-content]",
	Short: "Set Dockerfile source for app service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"dockerfile":  args[2],
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateSourceDockerfile", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], "app"); err != nil {
			return fmt.Errorf("apply Dockerfile source: %w", err)
		}
		fmt.Printf("Dockerfile set and deployed: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesSetBuildCmd = &cobra.Command{
	Use:   "set-build [project] [service] [type: nixpacks|herokuBuildpacks|dockerfile|none]",
	Short: "Set build type for app service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"type":        args[2],
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateBuild", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], "app"); err != nil {
			return fmt.Errorf("apply build type: %w", err)
		}
		fmt.Printf("Build type set and deployed: %s/%s -> %s\n", args[0], args[1], args[2])
		return nil
	},
}

var servicesUpdateRedirectsCmd = &cobra.Command{
	Use:   "update-redirects [project] [service] [type] [json-array]",
	Short: "Update redirect rules (JSON array of {regex,replacement,permanent})",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.updateRedirects", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"redirects":   mustParseJSON(args[3]),
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Redirects updated: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesUpdateBasicAuthCmd = &cobra.Command{
	Use:   "update-basic-auth [project] [service] [type] [json-array]",
	Short: "Update basic auth (JSON array of {username,password})",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.updateBasicAuth", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"basicAuth":   mustParseJSON(args[3]),
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Basic auth updated: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesUpdateResourcesCmd = &cobra.Command{
	Use:   "update-resources [project] [service] [type] [cpuLimit] [memoryLimit]",
	Short: "Update resource limits (CPU cores, memory MB)",
	Args:  cobra.ExactArgs(5),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[2] == "compose" {
			return fmt.Errorf("compose has no updateResources route; set resources per service in the compose file")
		}
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.updateResources", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"resources": map[string]any{
				"cpuLimit":    mustFloat(args[3]),
				"memoryLimit": mustFloat(args[4]),
			},
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], args[2]); err != nil {
			return fmt.Errorf("apply resources: %w", err)
		}
		fmt.Printf("Resources updated and applied: %s/%s (cpu=%s, mem=%sMB)\n", args[0], args[1], args[3], args[4])
		return nil
	},
}

var servicesUpdateDeployCmd = &cobra.Command{
	Use:   "update-deploy [project] [service] [type] [replicas]",
	Short: "Update deploy config (replicas count)",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[2] != "app" {
			return fmt.Errorf("only app services have updateDeploy; set compose replicas in the compose file")
		}
		c := newPanelClient()
		deploy, err := currentAppDeploy(c, args[0], args[1])
		if err != nil {
			return fmt.Errorf("inspect deploy config: %w", err)
		}
		deploy["replicas"] = mustInt(args[3])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"deploy":      deploy,
		}
		err = c.call(context.Background(), "/api/trpc/services.app.updateDeploy", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], args[2]); err != nil {
			return fmt.Errorf("apply deploy config: %w", err)
		}
		fmt.Printf("Deploy config updated and applied: %s/%s (replicas=%s)\n", args[0], args[1], args[3])
		return nil
	},
}

var servicesUpdateMaintenanceCmd = &cobra.Command{
	Use:   "update-maintenance [project] [service] [type] [true|false]",
	Short: "Toggle maintenance mode",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.updateMaintenance", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"maintenance": args[3] == "true",
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Maintenance mode: %s/%s -> %s\n", args[0], args[1], args[3])
		return nil
	},
}

var servicesRefreshTokenCmd = &cobra.Command{
	Use:   "refresh-token [project] [service] [type]",
	Short: "Refresh deploy token",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.refreshDeployToken", args[2])
		err := c.call(context.Background(), route, svcSelect(args), nil)
		if err != nil {
			return err
		}
		fmt.Printf("Token refreshed: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesLogsCmd = &cobra.Command{
	Use:   "logs [project] [service]",
	Short: "Get service logs",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		svcType, _ := cmd.Flags().GetString("type")
		composeService, _ := cmd.Flags().GetString("compose-service")
		limit, _ := cmd.Flags().GetInt("limit")
		if limit <= 0 {
			limit = 200
		}
		// The panel caps the log limit at 1000 with a validation error.
		if limit > 1000 {
			limit = 1000
		}

		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"limit":       limit,
		}
		// The panel serves compose stacks from a separate route.
		route := "/api/trpc/logs.queryServiceLogs"
		if svcType == "compose" {
			route = "/api/trpc/logs.queryComposeServiceLogs"
			if composeService != "" {
				input["composeInternalService"] = composeService
			}
		}

		var resp TRPCResponse[logQueryResult]
		if err := c.call(context.Background(), route, input, &resp); err != nil {
			return annotateLogError(err)
		}
		for _, line := range flattenLogLines(resp.JSON) {
			fmt.Println(line)
		}
		return nil
	},
}

// annotateLogError explains the panel's opaque log failures. The panel serves
// logs only from its own Loki deployment, so a failed internal fetch means log
// aggregation is off or easypanel-loki is down.
func annotateLogError(err error) error {
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{"fetch failed", "loki http", "loki query", "econnrefused", "enotfound"} {
		if strings.Contains(msg, marker) {
			return fmt.Errorf("%w\n\nThe panel could not reach its log store. "+
				"Logs come from Easypanel's own Loki service, which only exists when log "+
				"aggregation is enabled (Settings -> Logs, requires a license with advanced "+
				"monitoring). Check with: deploy-everything settings logs", err)
		}
	}
	return err
}

// logQueryResult mirrors the panel's log store response: label-grouped streams
// each holding [timestamp, line] pairs.
type logQueryResult struct {
	Entries []struct {
		Stream map[string]string   `json:"stream"`
		Values [][]json.RawMessage `json:"values"`
	} `json:"entries"`
}

// flattenLogLines returns log lines oldest first.
func flattenLogLines(r logQueryResult) []string {
	type row struct {
		ts   string
		line string
	}
	var rows []row
	for _, group := range r.Entries {
		for _, pair := range group.Values {
			if len(pair) < 2 {
				continue
			}
			rows = append(rows, row{ts: rawJSONText(pair[0]), line: rawJSONText(pair[1])})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if len(rows[i].ts) != len(rows[j].ts) {
			return len(rows[i].ts) < len(rows[j].ts)
		}
		return rows[i].ts < rows[j].ts
	})
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.line)
	}
	return out
}

func rawJSONText(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return strings.Trim(string(raw), `"`)
}

// --- Compose-specific ---

var servicesSetSourceInlineCmd = &cobra.Command{
	Use:   "set-source-inline [project] [service] [compose-content]",
	Short: "Set inline compose content (compose type)",
	Long: "Set inline compose content (compose type).\n\n" +
		"A 4-argument form [project] [service] [compose-file] [compose-content] is still\n" +
		"accepted for compatibility. The panel schema has no compose-file field, so that\n" +
		"argument is ignored.",
	Args: cobra.RangeArgs(3, 4),
	RunE: func(cmd *cobra.Command, args []string) error {
		project, service := args[0], args[1]
		content := args[2]
		if len(args) == 4 {
			// Legacy positional compose-file, dropped by the panel's zod schema.
			content = args[3]
			fmt.Fprintln(os.Stderr, "warning: the compose-file argument is ignored; the panel accepts only projectName, serviceName and content")
		}

		c := newPanelClient()
		input := map[string]any{
			"projectName": project,
			"serviceName": service,
			// Panel schema calls this field "content", not "composeContent".
			"content": content,
		}
		err := c.call(context.Background(), "/api/trpc/services.compose.updateSourceInline", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, project, service, "compose"); err != nil {
			return fmt.Errorf("apply inline source: %w", err)
		}
		fmt.Printf("Inline source set and deployed: %s/%s\n", project, service)
		return nil
	},
}

var servicesSetSourceGitComposeCmd = &cobra.Command{
	Use:   "set-source-git-compose [project] [service] [repo] [ref] [compose-file]",
	Short: "Set git source for compose service",
	Args:  cobra.ExactArgs(5),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		rootPath, _ := cmd.Flags().GetString("root-path")
		autoDeploy, _ := cmd.Flags().GetBool("auto-deploy")
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"repo":        args[2],
			"ref":         args[3],
			"composeFile": args[4],
			// Panel schema requires rootPath.
			"rootPath":   rootPath,
			"autoDeploy": autoDeploy,
		}
		err := c.call(context.Background(), "/api/trpc/services.compose.updateSourceGit", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], "compose"); err != nil {
			return fmt.Errorf("apply compose git source: %w", err)
		}
		fmt.Printf("Git compose source set and deployed: %s/%s -> %s@%s\n", args[0], args[1], args[2], args[3])
		return nil
	},
}
