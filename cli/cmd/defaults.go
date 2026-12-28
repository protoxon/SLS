package cmd

import (
	"encoding/json"

	"github.com/spf13/cobra"
	"github.com/protoxon/sls/cli/api"
	"github.com/protoxon/sls/cli/print"
)

func newDefaultsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "defaults",
		Short: "Manage defaults",
	}
	cmd.GroupID = groupManage
	addAPIFlags(cmd)
	addOutputFlag(cmd)
	cmd.AddCommand(
		command("ls", "List defaults", noArgs, func(cmd *cobra.Command, _ []string) error {
			return withAPI(cmd, func(c *api.Client, p *print.Printer) error {
				items, err := c.ListDefaults(cmdCtx(cmd))
				if err != nil {
					return err
				}
				return p.Write(items, defaultsTable(items))
			})
		}),
		command("inspect DEFAULTS", "Show a defaults document", exactArgs(1), func(cmd *cobra.Command, args []string) error {
			return withAPI(cmd, func(c *api.Client, p *print.Printer) error {
				raw, err := c.GetDefaults(cmdCtx(cmd), args[0])
				if err != nil {
					return err
				}
				return p.Write(json.RawMessage(raw), print.AsYAML(json.RawMessage(raw)))
			})
		}),
	)
	return cmd
}

func init() {
	rootCmd.AddCommand(newDefaultsCommand())
}
