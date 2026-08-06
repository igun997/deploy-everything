package cmd

import (
	"context"
	"fmt"

	"github.com/igun997/deploy-everything/internal/easypanel"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(settingsCmd)
}

var settingsCmd = &cobra.Command{
	Use:   "settings",
	Short: "Manage panel settings",
}

type panelDomainInfo struct {
	CustomPanelDomain  string `json:"customPanelDomain"`
	DefaultPanelDomain string `json:"defaultPanelDomain"`
	ServeOnIP          bool   `json:"serveOnIp"`
}

func init() {
	settingsCmd.AddCommand(settingsIPCmd)
	settingsCmd.AddCommand(settingsRefreshIPCmd)
	settingsCmd.AddCommand(settingsDomainCmd)
	settingsCmd.AddCommand(settingsSetDomainCmd)
	settingsCmd.AddCommand(settingsGithubTokenCmd)
	settingsCmd.AddCommand(settingsSetGithubTokenCmd)
	settingsCmd.AddCommand(settingsLECmd)
	settingsCmd.AddCommand(settingsSetLECmd)
	settingsCmd.AddCommand(settingsRestartCmd)
	settingsCmd.AddCommand(settingsChangeCredsCmd)
	settingsCmd.AddCommand(settingsLogsCmd)
	settingsCmd.AddCommand(settingsVersionCmd)
}

// logAggregationSettings mirrors the panel's `settings.logs` record. The panel
// returns null when log aggregation was never configured.
type logAggregationSettings struct {
	Enabled        bool   `json:"enabled"`
	RetentionType  string `json:"retentionType"`
	RetentionValue int    `json:"retentionValue"`
}

var settingsLogsCmd = &cobra.Command{
	Use:   "logs",
	Short: "Show log aggregation status (services logs needs it enabled)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[*logAggregationSettings]
		if err := c.call(context.Background(), "/api/trpc/logs.getSettings", nil, &resp); err != nil {
			return err
		}
		if resp.JSON == nil {
			fmt.Println("log aggregation: not configured (Loki is not deployed, so service logs are unavailable)")
			return nil
		}
		fmt.Printf("log aggregation: enabled=%v retention=%d %s\n",
			resp.JSON.Enabled, resp.JSON.RetentionValue, resp.JSON.RetentionType)
		return nil
	},
}

var settingsVersionCmd = &cobra.Command{
	Use:   "panel-version",
	Short: "Show the Easypanel version this CLI is talking to",
	RunE: func(cmd *cobra.Command, args []string) error {
		ep := easypanel.NewClient(getEndpoint(), getAPIKey())
		ver, err := ep.PanelVersion(context.Background())
		if err != nil {
			return err
		}
		tooOld, untested := easypanel.SupportRange(ver)
		fmt.Printf("Easypanel %s (supported %s..%s)\n", ver,
			easypanel.MinSupportedVersion, easypanel.MaxTestedVersion)
		if tooOld {
			fmt.Println("warning: older than the supported minimum, some routes may be missing")
		}
		if untested {
			fmt.Println("warning: newer than the newest tested release")
		}
		return nil
	},
}

var settingsIPCmd = &cobra.Command{
	Use:   "ip",
	Short: "Show server IP",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[string]
		err := c.call(context.Background(), "/api/trpc/settings.getServerIp", nil, &resp)
		if err != nil {
			return err
		}
		fmt.Println(resp.JSON)
		return nil
	},
}

var settingsRefreshIPCmd = &cobra.Command{
	Use:   "refresh-ip",
	Short: "Refresh server IP",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		err := c.call(context.Background(), "/api/trpc/settings.refreshServerIp", nil, nil)
		if err != nil {
			return err
		}
		fmt.Println("Server IP refreshed")
		return nil
	},
}

var settingsDomainCmd = &cobra.Command{
	Use:   "domain",
	Short: "Show panel domain config",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[panelDomainInfo]
		err := c.call(context.Background(), "/api/trpc/settings.getPanelDomain", nil, &resp)
		if err != nil {
			return err
		}
		d := resp.JSON
		fmt.Printf("Panel Domain:   %s\nDefault Domain: %s\nServe on IP:    %v\n", d.CustomPanelDomain, d.DefaultPanelDomain, d.ServeOnIP)
		return nil
	},
}

var settingsSetDomainCmd = &cobra.Command{
	Use:   "set-domain [panelDomain] [serveOnIp: true|false]",
	Short: "Set panel domain",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]any{
			"panelDomain": args[0],
			"serveOnIp":   args[1] == "true",
		}
		err := c.call(context.Background(), "/api/trpc/settings.setPanelDomain", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Panel domain set: %s\n", args[0])
		return nil
	},
}

var settingsGithubTokenCmd = &cobra.Command{
	Use:   "github-token",
	Short: "Show GitHub token",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[string]
		err := c.call(context.Background(), "/api/trpc/settings.getGithubToken", nil, &resp)
		if err != nil {
			return err
		}
		fmt.Println(resp.JSON)
		return nil
	},
}

var settingsSetGithubTokenCmd = &cobra.Command{
	Use:   "set-github-token [token]",
	Short: "Set GitHub token",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{"githubToken": args[0]}
		err := c.call(context.Background(), "/api/trpc/settings.setGithubToken", input, nil)
		if err != nil {
			return err
		}
		fmt.Println("GitHub token set")
		return nil
	},
}

var settingsLECmd = &cobra.Command{
	Use:   "letsencrypt",
	Short: "Show Let's Encrypt email",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		var resp TRPCResponse[string]
		err := c.call(context.Background(), "/api/trpc/settings.getLetsEncryptEmail", nil, &resp)
		if err != nil {
			return err
		}
		fmt.Println(resp.JSON)
		return nil
	},
}

var settingsSetLECmd = &cobra.Command{
	Use:   "set-letsencrypt [email]",
	Short: "Set Let's Encrypt email",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{"letsEncryptEmail": args[0]}
		err := c.call(context.Background(), "/api/trpc/settings.setLetsEncryptEmail", input, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Let's Encrypt email set: %s\n", args[0])
		return nil
	},
}

var settingsRestartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Restart Easypanel",
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		err := c.call(context.Background(), "/api/trpc/settings.restartEasypanel", nil, nil)
		if err != nil {
			return err
		}
		fmt.Println("Easypanel restarting...")
		return nil
	},
}

var settingsChangeCredsCmd = &cobra.Command{
	Use:   "change-password [email] [oldPassword] [newPassword]",
	Short: "Change credentials",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := newPanelClient()
		input := map[string]string{
			"email":       args[0],
			"oldPassword": args[1],
			"newPassword": args[2],
		}
		err := c.call(context.Background(), "/api/trpc/settings.changeCredentials", input, nil)
		if err != nil {
			return err
		}
		fmt.Println("Credentials changed")
		return nil
	},
}
