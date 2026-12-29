package scope

import (
	"fmt"
	"strings"

	"github.com/protoxon/sls/internal/api"
)

const (
	AppAdmin = "app:admin"
	Node     = "node"

	ServersRead  = "servers:read"
	ServersWrite = "servers:write"
	ServersAll   = "servers:*"

	BlueprintsRead  = "blueprints:read"
	BlueprintsWrite = "blueprints:write"
	BlueprintsAll   = "blueprints:*"

	NodesRead  = "nodes:read"
	NodesWrite = "nodes:write"
	NodesAll   = "nodes:*"

	EventsRead = "events:read"

	TokensRead  = "tokens:read"
	TokensWrite = "tokens:write"
	TokensAll   = "tokens:*"

	RegistryRead     = "registry:read"
	RegistryWrite    = "registry:write"
	RegistrySnapshot = "registry:snapshot"
	RegistryAll      = "registry:*"
)

// Info describes a grantable scope for API responses and the CLI picker.
type Info = api.ScopeInfo

var catalog = []Info{
	{Scope: AppAdmin, Description: "Full control of the control plane", Group: "Admin"},
	{Scope: Node, Description: "Daemon identity for a node", Group: "Admin"},
	{Scope: ServersRead, Description: "List servers and view status, logs, and stats", Group: "Servers"},
	{Scope: ServersWrite, Description: "Create, delete, and control servers", Group: "Servers"},
	{Scope: ServersAll, Description: "All server permissions", Group: "Servers"},
	{Scope: BlueprintsRead, Description: "List blueprints, mixins, defaults, and software", Group: "Blueprints"},
	{Scope: BlueprintsWrite, Description: "Reload blueprints and software", Group: "Blueprints"},
	{Scope: BlueprintsAll, Description: "All blueprint permissions", Group: "Blueprints"},
	{Scope: NodesRead, Description: "List nodes and view system info", Group: "Nodes"},
	{Scope: NodesWrite, Description: "Drain and update nodes", Group: "Nodes"},
	{Scope: NodesAll, Description: "All node permissions", Group: "Nodes"},
	{Scope: EventsRead, Description: "Subscribe to server events", Group: "Events"},
	{Scope: TokensRead, Description: "List tokens you could have created", Group: "Tokens"},
	{Scope: TokensWrite, Description: "Create and revoke tokens within your scopes", Group: "Tokens"},
	{Scope: TokensAll, Description: "All token permissions", Group: "Tokens"},
	{Scope: RegistryRead, Description: "Pull and list volumes from the Controller registry", Group: "Registry"},
	{Scope: RegistryWrite, Description: "Push and delete volumes on the Controller registry", Group: "Registry"},
	{Scope: RegistrySnapshot, Description: "Push snapshots to the Controller registry", Group: "Registry"},
	{Scope: RegistryAll, Description: "All registry permissions", Group: "Registry"},
}

var known map[string]struct{}

func init() {
	known = make(map[string]struct{}, len(catalog))
	for _, info := range catalog {
		known[info.Scope] = struct{}{}
	}
}

// All returns every grantable scope string, including wildcards.
func All() []string {
	out := make([]string, 0, len(catalog))
	for _, info := range catalog {
		out = append(out, info.Scope)
	}
	return out
}

// Catalog returns scope metadata for pickers and API responses.
func Catalog() []Info {
	out := make([]Info, len(catalog))
	copy(out, catalog)
	return out
}

// Known reports whether scope is in the catalog.
func Known(s string) bool {
	_, ok := known[s]
	return ok
}

// Allows reports whether have authorizes need.
// app:admin implies every user scope but not node. node implies registry:read
// and registry:snapshot. write does not imply read.
func Allows(have []string, need string) bool {
	if need == "" {
		return true
	}
	for _, s := range have {
		if s == "*" || s == need {
			return true
		}
		if s == AppAdmin && need != Node {
			return true
		}
		if s == Node && (need == RegistryRead || need == RegistrySnapshot) {
			return true
		}
		if strings.HasSuffix(s, ":*") {
			prefix := strings.TrimSuffix(s, "*")
			if strings.HasPrefix(need, prefix) {
				return true
			}
		}
	}
	return false
}

// AllowsAny reports whether have authorizes at least one of needs.
func AllowsAny(have []string, needs ...string) bool {
	for _, need := range needs {
		if Allows(have, need) {
			return true
		}
	}
	return false
}

// CanGrant reports whether a caller with have may mint a token with want.
// A Unix-local connection or app:admin may grant any known scope, including node.
// A user PAT can never grant node, and may only grant scopes it already allows.
func CanGrant(have []string, want []string, local bool) error {
	admin := local || Allows(have, AppAdmin)
	for _, w := range want {
		if !Known(w) {
			return fmt.Errorf("unknown scope %s", w)
		}
		if admin {
			continue
		}
		if w == Node {
			return fmt.Errorf("cannot grant %s", w)
		}
		if !Allows(have, w) {
			return fmt.Errorf("cannot grant %s", w)
		}
	}
	return nil
}

// CanManage reports whether a caller may list, show, revoke, or delete a key
// whose scopes are target. Admin and local callers can manage every key.
func CanManage(have []string, target []string, local bool) bool {
	return CanGrant(have, target, local) == nil
}

// Grantable returns catalog entries the caller may assign to a new token.
func Grantable(have []string, local bool) []Info {
	out := make([]Info, 0, len(catalog))
	for _, info := range catalog {
		if CanGrant(have, []string{info.Scope}, local) == nil {
			out = append(out, info)
		}
	}
	return out
}
