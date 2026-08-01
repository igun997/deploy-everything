package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(certsCmd)
}

var certsCmd = &cobra.Command{
	Use:   "certs",
	Short: "List SSL certificates",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[[]map[string]any]
		err := c.call(context.Background(), "/api/trpc/certificates.listCertificates", nil, &resp)
		if err != nil {
			return err
		}
		for _, cert := range resp.JSON {
			if domain, ok := cert["domain"].(map[string]any); ok {
				fmt.Println(domain["main"])
			}
		}
		return nil
	},
}
