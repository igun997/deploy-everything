package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(whoamiCmd)
}

type userInfo struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Email     string `json:"email"`
	Admin     bool   `json:"admin"`
	APIToken  string `json:"apiToken"`
}

var whoamiCmd = &cobra.Command{
	Use:   "whoami",
	Short: "Show current authenticated user",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[userInfo]
		err := c.call(context.Background(), "/api/trpc/auth.getUser", nil, &resp)
		if err != nil {
			return err
		}
		u := resp.JSON
		fmt.Printf("ID:    %s\nEmail: %s\nAdmin: %v\n", u.ID, u.Email, u.Admin)
		return nil
	},
}
