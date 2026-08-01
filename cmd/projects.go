package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(projectsCmd)
}

var projectsCmd = &cobra.Command{
	Use:   "projects",
	Short: "Manage projects",
}

type projectInfo struct {
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type serviceInfo struct {
	Type         string `json:"type"`
	ProjectName  string `json:"projectName"`
	Name         string `json:"name"`
	ServiceName  string `json:"serviceName"`
	Enabled      bool   `json:"enabled"`
	Image        string `json:"image,omitempty"`
	DatabaseName string `json:"databaseName,omitempty"`
}

type projectInspect struct {
	Project  projectInfo   `json:"project"`
	Services []serviceInfo `json:"services"`
}

func init() {
	projectsCmd.AddCommand(projectsListCmd)
	projectsCmd.AddCommand(projectsCreateCmd)
	projectsCmd.AddCommand(projectsDestroyCmd)
	projectsCmd.AddCommand(projectsInspectCmd)
}

var projectsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all projects",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[[]projectInfo]
		err := c.call(context.Background(), "/api/trpc/projects.listProjects", nil, &resp)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tCREATED")
		for _, p := range resp.JSON {
			fmt.Fprintf(w, "%s\t%s\n", p.Name, p.CreatedAt)
		}
		return w.Flush()
	},
}

var projectsCreateCmd = &cobra.Command{
	Use:   "create [name]",
	Short: "Create a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[projectInfo]
		err := c.call(context.Background(), "/api/trpc/projects.createProject", map[string]string{"name": args[0]}, &resp)
		if err != nil {
			return err
		}
		fmt.Printf("Created project: %s\n", resp.JSON.Name)
		return nil
	},
}

var projectsDestroyCmd = &cobra.Command{
	Use:   "destroy [name]",
	Short: "Destroy a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		err := c.call(context.Background(), "/api/trpc/projects.destroyProject", map[string]string{"name": args[0]}, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Destroyed project: %s\n", args[0])
		return nil
	},
}

var projectsInspectCmd = &cobra.Command{
	Use:   "inspect [name]",
	Short: "Inspect a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[projectInspect]
		err := c.call(context.Background(), "/api/trpc/projects.inspectProject", map[string]string{"projectName": args[0]}, &resp)
		if err != nil {
			return err
		}
		p := resp.JSON
		fmt.Printf("Project: %s (created: %s)\n", p.Project.Name, p.Project.CreatedAt)
		if len(p.Services) > 0 {
			fmt.Println("Services:")
			for _, s := range p.Services {
				name := s.ServiceName
				if name == "" {
					name = s.Name
				}
				fmt.Printf("  - %s (type: %s, enabled: %v)\n", name, s.Type, s.Enabled)
			}
		}
		return nil
	},
}
