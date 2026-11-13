// Command qbt-ai is an agent-first command-line client for qBittorrent 5.x.
package main

import (
	"os"

	"github.com/volkantasci/qbt-ai/internal/cli"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = ""

func main() {
	if version != "" {
		cli.Version = version
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
