package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(wordpressCmd)
}

var wordpressCmd = &cobra.Command{
	Use:   "wordpress",
	Short: "WordPress-specific commands",
}

func init() {
	wordpressCmd.AddCommand(wpInitCmd)
	wordpressCmd.AddCommand(wpCreateUserCmd)
	wordpressCmd.AddCommand(wpDeleteUserCmd)
	wordpressCmd.AddCommand(wpUpdateUserCmd)
}

var wpInitCmd = &cobra.Command{
	Use:   "init [project] [service]",
	Short: "Initialize WordPress service",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := svcSelect(args)
		err := c.call(context.Background(), "/api/trpc/services.wordpress.initService", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("WordPress initialized: %s/%s\n", args[0], args[1])
		return nil
	},
}

var wpCreateUserCmd = &cobra.Command{
	Use:   "create-user [project] [service] [username] [password] [email]",
	Short: "Create WordPress user",
	Args:  cobra.ExactArgs(5),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"username":    args[2],
			"password":    args[3],
			"email":       args[4],
		}
		err := c.call(context.Background(), "/api/trpc/services.wordpress.createUser", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("WordPress user created: %s\n", args[2])
		return nil
	},
}

var wpDeleteUserCmd = &cobra.Command{
	Use:   "delete-user [project] [service] [username]",
	Short: "Delete WordPress user",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"username":    args[2],
		}
		err := c.call(context.Background(), "/api/trpc/services.wordpress.deleteUser", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("WordPress user deleted: %s\n", args[2])
		return nil
	},
}

var wpUpdateUserCmd = &cobra.Command{
	Use:   "update-user [project] [service] [username] [password]",
	Short: "Update WordPress user password",
	Args:  cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"projectName": args[0],
			"serviceName": args[1],
			"username":    args[2],
			"password":    args[3],
		}
		err := c.call(context.Background(), "/api/trpc/services.wordpress.updateUser", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("WordPress user updated: %s\n", args[2])
		return nil
	},
}
