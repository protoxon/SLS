package cmd

import (
	"github.com/protoxon/sls/cli/api"
	"github.com/protoxon/sls/cli/print"
	"github.com/spf13/cobra"
)

func newPowerCommand(use, action, short string) *cobra.Command {
	return command(use+" SERVER", short, exactArgs(1), func(cmd *cobra.Command, args []string) error {
		return withServer(cmd, args[0], func(c *api.Client, p *print.Printer, server api.Server) error {
			if err := c.Power(cmdCtx(cmd), server.Id, action); err != nil {
				return err
			}
			raw := actionResult{Server: server.Id, Action: action}
			return p.Write(raw, actionFields(server.Id, action))
		})
	})
}
