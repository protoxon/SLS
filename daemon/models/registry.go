package models

import "github.com/protoxon/sls/internal/api"

// RegistrySnapshot is the pull-credential set a node caches from Controller.
type RegistrySnapshot = api.RegistrySnapshot

// RegistryCredential is a pull login for one registry host.
type RegistryCredential = api.RegistryCredential

// HeartbeatResponse is returned after a successful heartbeat.
type HeartbeatResponse = api.HeartbeatResponse
