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
	Short: "Create domain pointing to service (port 80)",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"id":                  args[2],
			"https":               true,
			"host":                args[2],
			"path":                "/",
			"middlewares":         []string{},
			"certificateResolver": "letsencrypt",
			"destinationType":     "service",
			"serviceDestination": map[string]any{
				"protocol":    "http",
				"port":        80,
				"path":        "/",
				"projectName": args[0],
				"serviceName": args[1],
			},
		}
		err := c.call(context.Background(), "/api/trpc/domains.createDomain", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Domain created: %s -> %s/%s\n", args[2], args[0], args[1])
		return nil
	},
}

var domainsDeleteCmd = &cobra.Command{
	Use:   "delete [domain-id]",
	Short: "Delete a domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{"id": args[0]}
		err := c.call(context.Background(), "/api/trpc/domains.deleteDomain", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Deleted domain: %s\n", args[0])
		return nil
	},
}
