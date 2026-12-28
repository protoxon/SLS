package api

// RegistrySnapshot is the pull-credential set Controller sends to a node.
type RegistrySnapshot struct {
	Revision    string               `json:"revision"`
	Credentials []RegistryCredential `json:"credentials"`
	// Insecure is registry hosts that should be reached with HTTP.
	// The default registry's host is included when registry.insecure is set,
	// even when that host has no pull credential.
	Insecure []string `json:"insecure,omitempty"`
}

// RegistryCredential is a pull login for one registry host.
type RegistryCredential struct {
	Host     string `json:"host"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
}
