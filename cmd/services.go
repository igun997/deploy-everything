package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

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
}

func svcSelect(args []string) map[string]string {
	return map[string]string{
		"projectName": args[0],
		"serviceName": args[1],
	}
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
		fmt.Printf("Image set: %s/%s -> %s\n", args[0], args[1], args[2])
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
		fmt.Printf("Env updated: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesSetGitCmd = &cobra.Command{
	Use:   "set-git [project] [service] [repo] [branch]",
	Short: "Set Git source for app service",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"repo":        args[2],
			"branch":      args[3],
			"autoDeploy":  true,
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateSourceGit", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Git source set: %s/%s -> %s@%s\n", args[0], args[1], args[2], args[3])
		return nil
	},
}

var servicesSetGithubCmd = &cobra.Command{
	Use:   "set-github [project] [service] [owner] [repo] [branch]",
	Short: "Set GitHub source for app service",
	Args:  cobra.ExactArgs(5),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"owner":       args[2],
			"repo":        args[3],
			"branch":      args[4],
			"autoDeploy":  true,
		}
		err := c.call(context.Background(), "/api/trpc/services.app.updateSourceGithub", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("GitHub source set: %s/%s -> %s/%s@%s\n", args[0], args[1], args[2], args[3], args[4])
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
		fmt.Printf("Dockerfile set: %s/%s\n", args[0], args[1])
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
		fmt.Printf("Build type set: %s/%s -> %s\n", args[0], args[1], args[2])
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
		fmt.Printf("Resources updated: %s/%s (cpu=%s, mem=%sMB)\n", args[0], args[1], args[3], args[4])
		return nil
	},
}

var servicesUpdateDeployCmd = &cobra.Command{
	Use:   "update-deploy [project] [service] [type] [replicas]",
	Short: "Update deploy config (replicas count)",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/services.%s.updateDeploy", args[2])
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"replicas":    mustInt(args[3]),
		}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Deploy config updated: %s/%s (replicas=%s)\n", args[0], args[1], args[3])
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
		input := map[string]string{
			"projectName": args[0],
			"serviceName": args[1],
		}
		var resp TRPCResponse[string]
		err := c.call(context.Background(), "/api/trpc/logs.getServiceLogs", input, &resp)
		if err != nil {
			return err
		}
		fmt.Println(resp.JSON)
		return nil
	},
}

// --- Compose-specific ---

var servicesSetSourceInlineCmd = &cobra.Command{
	Use:   "set-source-inline [project] [service] [compose-file] [compose-content]",
	Short: "Set inline compose content (compose type)",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName":    args[0],
			"serviceName":    args[1],
			"composeFile":    args[2],
			"composeContent": args[3],
		}
		err := c.call(context.Background(), "/api/trpc/services.compose.updateSourceInline", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Inline source set: %s/%s\n", args[0], args[1])
		return nil
	},
}

var servicesSetSourceGitComposeCmd = &cobra.Command{
	Use:   "set-source-git-compose [project] [service] [repo] [ref] [compose-file]",
	Short: "Set git source for compose service",
	Args:  cobra.ExactArgs(5),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"repo":        args[2],
			"ref":         args[3],
			"composeFile": args[4],
			"autoDeploy":  true,
		}
		err := c.call(context.Background(), "/api/trpc/services.compose.updateSourceGit", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Git compose source set: %s/%s -> %s@%s\n", args[0], args[1], args[2], args[3])
		return nil
	},
}
