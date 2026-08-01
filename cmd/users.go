package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(usersCmd)
}

var usersCmd = &cobra.Command{
	Use:   "users",
	Short: "Manage panel users",
}

func init() {
	usersCmd.AddCommand(usersListCmd)
	usersCmd.AddCommand(usersCreateCmd)
	usersCmd.AddCommand(usersUpdateCmd)
	usersCmd.AddCommand(usersDestroyCmd)
}

type userListResp struct {
	Users []userInfo `json:"users"`
}

var usersListCmd = &cobra.Command{
	Use:   "list",
	Short: "List users",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[userListResp]
		err := c.call(context.Background(), "/api/trpc/users.listUsers", nil, &resp)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tEMAIL\tADMIN\tCREATED")
		for _, u := range resp.JSON.Users {
			fmt.Fprintf(w, "%s\t%s\t%v\t%s\n", u.ID, u.Email, u.Admin, u.CreatedAt)
		}
		return w.Flush()
	},
}

var usersCreateCmd = &cobra.Command{
	Use:   "create [email] [password]",
	Short: "Create a user",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"email":    args[0],
			"password": args[1],
		}
		err := c.call(context.Background(), "/api/trpc/users.createUser", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("User created: %s\n", args[0])
		return nil
	},
}

var usersUpdateCmd = &cobra.Command{
	Use:   "update [userId] [email]",
	Short: "Update a user",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"id":    args[0],
			"email": args[1],
		}
		err := c.call(context.Background(), "/api/trpc/users.updateUser", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("User updated: %s\n", args[0])
		return nil
	},
}

var usersDestroyCmd = &cobra.Command{
	Use:   "destroy [userId]",
	Short: "Destroy a user",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{"id": args[0]}
		err := c.call(context.Background(), "/api/trpc/users.destroyUser", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("User destroyed: %s\n", args[0])
		return nil
	},
}
