package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(domainsCmd)
}

var domainsCmd = &cobra.Command{
	Use:   "domains",
	Short: "Manage domains",
}

type domainInfo struct {
	ID                  string `json:"id"`
	HTTPS               bool   `json:"https"`
	Host                string `json:"host"`
	Path                string `json:"path"`
	CertificateResolver string `json:"certificateResolver"`
	DestinationType     string `json:"destinationType"`
}

func init() {
	domainsCmd.AddCommand(domainsListCmd)
	domainsCmd.AddCommand(domainsCreateCmd)
	domainsCmd.AddCommand(domainsDeleteCmd)

	domainsCreateCmd.Flags().Int("port", 80, "Container port to route to")
	domainsCreateCmd.Flags().Bool("https", true, "Serve over HTTPS")
	domainsCreateCmd.Flags().Bool("wildcard", false, "Treat host as a wildcard domain")
	domainsCreateCmd.Flags().String("path", "/", "Request path to route")
	domainsCreateCmd.Flags().String("certificate-resolver", "letsencrypt", "Traefik certificate resolver")
	domainsCreateCmd.Flags().String("compose-service", "", "Route to an internal compose service")
	domainsCreateCmd.Flags().String("type", "app", "Service type to redeploy: app or compose")
}

var domainsListCmd = &cobra.Command{
	Use:   "list [project] [service]",
	Short: "List domains for a service",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{
			"projectName": args[0],
			"serviceName": args[1],
		}
		var resp TRPCResponse[[]domainInfo]
		err := c.call(context.Background(), "/api/trpc/domains.listDomains", input, &resp)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tHOST\tHTTPS\tPATH")
		for _, d := range resp.JSON {
			fmt.Fprintf(w, "%s\t%s\t%v\t%s\n", d.ID, d.Host, d.HTTPS, d.Path)
		}
		return w.Flush()
	},
}

var domainsCreateCmd = &cobra.Command{
	Use:   "create [project] [service] [host]",
	Short: "Create domain pointing to service",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		port, _ := cmd.Flags().GetInt("port")
		https, _ := cmd.Flags().GetBool("https")
		wildcard, _ := cmd.Flags().GetBool("wildcard")
		path, _ := cmd.Flags().GetString("path")
		resolver, _ := cmd.Flags().GetString("certificate-resolver")
		composeService, _ := cmd.Flags().GetString("compose-service")
		svcType, _ := cmd.Flags().GetString("type")
		if composeService != "" {
			svcType = "compose"
		}
		if svcType != "app" && svcType != "compose" {
			return fmt.Errorf("domain redeploy type must be app or compose, got %q", svcType)
		}

		destination := map[string]any{
			"protocol":    "http",
			"port":        port,
			"path":        path,
			"projectName": args[0],
			"serviceName": args[1],
		}
		if composeService != "" {
			destination["composeService"] = composeService
		}

		input := map[string]any{
			"id":                  args[2],
			"https":               https,
			"host":                args[2],
			"path":                path,
			"middlewares":         []string{},
			"certificateResolver": resolver,
			// Panel schema requires wildcard; omitting it fails validation.
			"wildcard":           wildcard,
			"destinationType":    "service",
			"serviceDestination": destination,
		}
		err := c.call(context.Background(), "/api/trpc/domains.createDomain", input, nil)
		if err != nil {
			return err
		}
		if err := redeployAfterConfig(c, args[0], args[1], svcType); err != nil {
			return fmt.Errorf("apply domain: %w", err)
		}
		fmt.Printf("Domain created and deployed: %s -> %s/%s\n", args[2], args[0], args[1])
		return nil
	},
}

var domainsDeleteCmd = &cobra.Command{
	Use:   "delete [project] [service] [type] [domain-id]",
	Short: "Delete a domain and redeploy its app or compose service",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		svcType := args[2]
		if svcType != "app" && svcType != "compose" {
			return fmt.Errorf("domain redeploy type must be app or compose, got %q", svcType)
		}

		c := newPanelClient()
		input := map[string]string{"id": args[3]}
		if err := c.call(context.Background(), "/api/trpc/domains.deleteDomain", input, nil); err != nil {
			return err
		}
		var deployErr error
		for attempt := 0; attempt < 2; attempt++ {
			deployErr = redeployAfterConfig(c, args[0], args[1], svcType)
			if deployErr == nil {
				break
			}
		}
		if deployErr != nil {
			return fmt.Errorf("domain %s was deleted, but routing redeploy failed after 2 attempts: %w; run `services deploy %s %s %s` manually", args[3], deployErr, args[0], args[1], svcType)
		}
		fmt.Printf("Deleted domain and deployed: %s\n", args[3])
		return nil
	},
}
