package router

import (
	"github.com/protoxon/sls/controller/auth"
	"github.com/protoxon/sls/controller/blueprint"
	"github.com/protoxon/sls/controller/client"
	"github.com/protoxon/sls/controller/node"
	"github.com/protoxon/sls/controller/server"
	"github.com/protoxon/sls/controller/software"
)

// Resources holds shared dependencies for an API server.
type Resources struct {
	ServerManager     *server.Manager
	BlueprintRegistry *blueprint.BlueprintRegistry
	MixinRegistry     *blueprint.MixinRegistry
	DefaultsRegistry  *blueprint.DefaultsRegistry
	SoftwareRegistry  *software.Registry
	NodeManager       *node.Manager
	Client            *client.Client
	KeyService        *auth.KeyService
}
