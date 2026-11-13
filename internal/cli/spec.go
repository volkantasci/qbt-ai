// Package cli implements the qbt-ai command tree. Every command is described
// by a Spec; the same Spec drives argument parsing, the confirmation gate,
// `qbt-ai schema`, and the contract tests, so the documentation an agent
// reads cannot drift from what the binary does.
package cli

import (
	"sort"
	"strings"

	"github.com/spf13/pflag"
)

// Confirm says when a command needs --yes.
type Confirm string

const (
	// ConfirmNever: reads, and commands that only create something new.
	ConfirmNever Confirm = "never"
	// ConfirmBulk: needs --yes when torrents were selected by --all,
	// --filter, --category, --tag, or --name instead of by hash.
	ConfirmBulk Confirm = "bulk"
	// ConfirmAlways: destructive or settings-changing; always needs --yes.
	ConfirmAlways Confirm = "always"
)

// Arg documents one positional argument.
type Arg struct {
	Name       string `json:"name"`
	Required   bool   `json:"required"`
	Repeatable bool   `json:"repeatable"`
	Desc       string `json:"description"`
}

// Spec describes one leaf command.
type Spec struct {
	Path    string // space-separated, for example "torrent delete"
	Summary string
	Long    string
	Args    []Arg
	// Selectors adds the shared torrent selectors (hash arguments, --filter,
	// --category, --tag, --name, --all).
	Selectors bool
	Mutating  bool
	Confirm   Confirm
	// MinVersion is the oldest qBittorrent release the whole command works
	// on. Flags with a newer requirement check it themselves.
	MinVersion string
	Endpoints  []string
	// Offline commands never contact the server.
	Offline bool
	// Output is a zero value of the success document type.
	Output any
	// OutputNote explains any variation of the output, such as --fields.
	OutputNote string
	// AltOutputs are other document types the command can return (named in
	// OutputNote); they are added to the schema definitions.
	AltOutputs []any
	Examples   []string
	Flags      func(fs *pflag.FlagSet)
	// Enums lists the accepted values of string flags.
	Enums map[string][]string
	Run   func(c *Ctx) (any, error)
	// Columns picks and orders table columns for --human.
	Columns []string
}

// BaselineVersion is the oldest qBittorrent release qbt-ai supports.
const BaselineVersion = "5.0.0"

func (s *Spec) minVersion() string {
	if s.MinVersion == "" {
		return BaselineVersion
	}
	return s.MinVersion
}

func (s *Spec) confirm() Confirm {
	if s.Confirm == "" {
		return ConfirmNever
	}
	return s.Confirm
}

func (s *Spec) parts() []string { return strings.Fields(s.Path) }

// groupSummaries describes the non-leaf nodes of the command tree.
var groupSummaries = map[string]string{
	"config":             "Manage connection profiles in the config file",
	"app":                "Application info, preferences, cookies, API key, server filesystem",
	"app prefs":          "Read and change qBittorrent preferences",
	"app cookies":        "Cookies qBittorrent sends when it downloads .torrent files",
	"app api-key":        "Rotate or delete the WebUI API key",
	"app clientdata":     "WebUI client data store",
	"transfer":           "Global transfer statistics, speed limits, and session control",
	"transfer limits":    "Global speed limits",
	"transfer alt-speed": "Alternative speed limit mode",
	"torrent":            "List, add, control, and inspect torrents",
	"torrent queue":      "Move torrents in the download queue",
	"torrent tag":        "Assign tags to torrents",
	"torrent files":      "Files inside a torrent",
	"torrent trackers":   "Trackers of a torrent",
	"torrent webseeds":   "Web seeds of a torrent",
	"torrent peers":      "Peers of a torrent",
	"torrent metadata":   "Fetch and inspect torrent metadata without adding the torrent",
	"torrent ssl":        "SSL parameters of an SSL torrent",
	"category":           "Manage categories",
	"tag":                "Manage the tag list",
	"rss":                "RSS feeds and auto-download rules",
	"rss feed":           "Add and configure RSS feeds",
	"rss folder":         "RSS folders",
	"rss rule":           "RSS auto-download rules",
	"search":             "Search with qBittorrent's search plugins",
	"search plugin":      "Manage search plugins",
	"log":                "qBittorrent logs",
	"sync":               "Incremental state by response id",
	"creator":            "Torrent creation tasks",
}

// allSpecs returns every leaf command, sorted by path.
func allSpecs() []*Spec {
	var specs []*Spec
	for _, group := range specGroups {
		specs = append(specs, group()...)
	}
	sort.SliceStable(specs, func(i, j int) bool { return specs[i].Path < specs[j].Path })
	return specs
}

// specGroups lists the functions that define commands. Each command file
// appends to it from a package-level var initializer.
var specGroups []func() []*Spec

func register(group func() []*Spec) bool {
	specGroups = append(specGroups, group)
	return true
}
