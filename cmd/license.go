package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(licenseCmd)
}

var licenseCmd = &cobra.Command{
	Use:   "license",
	Short: "Manage license (lemon/portal)",
}

func init() {
	licenseCmd.AddCommand(licenseGetCmd)
	licenseCmd.AddCommand(licenseActivateCmd)
	licenseCmd.AddCommand(licenseDeactivateCmd)
}

var licenseGetCmd = &cobra.Command{
	Use:   "get [lemon|portal]",
	Short: "Get license payload",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/%sLicense.getLicensePayload", args[0])
		var resp TRPCResponse[any]
		err := c.call(context.Background(), route, nil, &resp)
		if err != nil {
			return err
		}
		printJSON(resp.JSON)
		return nil
	},
}

var licenseActivateCmd = &cobra.Command{
	Use:   "activate [lemon|portal] [key]",
	Short: "Activate a license",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/%sLicense.activate", args[0])
		input := map[string]string{"key": args[1]}
		err := c.call(context.Background(), route, input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("License activated (%s)\n", args[0])
		return nil
	},
}

var licenseDeactivateCmd = &cobra.Command{
	Use:   "deactivate [lemon|portal]",
	Short: "Deactivate license",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		route := fmt.Sprintf("/api/trpc/%sLicense.deactivate", args[0])
		err := c.call(context.Background(), route, nil, nil)
		if err != nil {
			return err
		}
		fmt.Printf("License deactivated (%s)\n", args[0])
		return nil
	},
}
