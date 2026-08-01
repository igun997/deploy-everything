package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(actionsCmd)
}

var actionsCmd = &cobra.Command{
	Use:   "actions",
	Short: "Manage deployment actions",
}

func init() {
	actionsCmd.AddCommand(actionsListCmd)
	actionsCmd.AddCommand(actionsGetCmd)
	actionsCmd.AddCommand(actionsKillCmd)
}

var actionsListCmd = &cobra.Command{
	Use:   "list [project] [service]",
	Short: "List deployment actions",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{
			"projectName": args[0],
			"serviceName": args[1],
		}
		var resp TRPCResponse[[]map[string]any]
		err := c.call(context.Background(), "/api/trpc/actions.listActions", input, &resp)
		if err != nil {
			return err
		}
		for _, a := range resp.JSON {
			fmt.Printf("[%v] %v - %v (%v)\n", a["status"], a["type"], a["createdAt"], a["id"])
		}
		return nil
	},
}

var actionsGetCmd = &cobra.Command{
	Use:   "get [actionId]",
	Short: "Get action detail with logs",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{"id": args[0]}
		var resp TRPCResponse[map[string]any]
		err := c.call(context.Background(), "/api/trpc/actions.getAction", input, &resp)
		if err != nil {
			return err
		}
		printJSON(resp.JSON)
		return nil
	},
}

var actionsKillCmd = &cobra.Command{
	Use:   "kill [actionId]",
	Short: "Kill a running action",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{"id": args[0]}
		err := c.call(context.Background(), "/api/trpc/actions.killAction", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Killed action: %s\n", args[0])
		return nil
	},
}
