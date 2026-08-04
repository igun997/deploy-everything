package cmd

import (
	"fmt"

	"github.com/igun997/deploy-everything/internal/version"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(versionCmd)
	rootCmd.Version = version.String()
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print build version, commit and date",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println(version.String())
		return nil
	},
}
