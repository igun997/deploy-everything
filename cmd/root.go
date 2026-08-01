package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "deploy-everything",
	Short: "CLI to control Easypanel via tRPC API",
}

func Execute() error {
	return rootCmd.Execute()
}

func getEndpoint() string {
	v := os.Getenv("EASYPANEL_ENDPOINT")
	if v == "" {
		fmt.Fprintln(os.Stderr, "EASYPANEL_ENDPOINT not set")
		os.Exit(1)
	}
	return v
}

func getAPIKey() string {
	v := os.Getenv("EASYPANEL_API_KEY")
	if v == "" {
		fmt.Fprintln(os.Stderr, "EASYPANEL_API_KEY not set")
		os.Exit(1)
	}
	return v
}
