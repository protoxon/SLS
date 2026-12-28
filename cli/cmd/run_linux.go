//go:build linux

package cmd

import (
	controllercmd "github.com/protoxon/sls/controller/cmd"
	daemoncmd "github.com/protoxon/sls/daemon/cmd"
	runcmd "github.com/protoxon/sls/run/cmd"
)

func init() {
	cmd := runcmd.Command()
	cmd.AddCommand(controllercmd.Command())
	cmd.AddCommand(daemoncmd.Command())
	addServerCommand(cmd)
}
