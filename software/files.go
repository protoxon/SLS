package officialsoftware

import "embed"

// Files holds the official software definitions compiled into Controller.
//
//go:embed paper.yml spigot.yml
var Files embed.FS
