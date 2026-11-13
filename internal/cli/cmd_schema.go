package cli

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/schema"
)

// FlagDoc describes one flag in the schema document.
type FlagDoc struct {
	Name        string   `json:"name"`
	Type        string   `json:"type" desc:"bool, string, int, float, or list (repeatable or comma-separated)."`
	Default     string   `json:"default,omitempty" desc:"Default value as text; absent when the default is empty or false."`
	Enum        []string `json:"enum,omitempty"`
	Env         string   `json:"env,omitempty" desc:"Environment variable that sets the same option."`
	Description string   `json:"description"`
}

// SelectorDoc describes one of the shared torrent selectors.
type SelectorDoc struct {
	Selector    string   `json:"selector"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
}

// CommandDoc describes one command in the schema document.
type CommandDoc struct {
	Path         string        `json:"path"`
	Summary      string        `json:"summary"`
	Description  string        `json:"description,omitempty"`
	Args         []Arg         `json:"args"`
	Flags        []FlagDoc     `json:"flags"`
	Selectors    bool          `json:"selectors" desc:"True when the command takes the shared torrent selectors listed at the top level."`
	Mutating     bool          `json:"mutating" desc:"True when the command changes server or config state; such commands accept --yes and --dry-run."`
	Confirmation string        `json:"confirmation" enum:"never,bulk,always" desc:"When --yes is required: never; bulk (only when torrents are selected by something other than hashes); always."`
	MinVersion   string        `json:"min_version" desc:"Oldest qBittorrent release the command works on."`
	Endpoints    []string      `json:"endpoints" desc:"WebUI API endpoints the command calls."`
	Offline      bool          `json:"offline" desc:"True when the command never contacts the server."`
	Output       schema.Schema `json:"output" desc:"JSON Schema of the success document."`
	OutputNote   string        `json:"output_note,omitempty"`
	Examples     []string      `json:"examples"`
}

// SchemaDoc is the output of `qbt-ai schema`.
type SchemaDoc struct {
	Tool            string                   `json:"tool"`
	Version         string                   `json:"version"`
	ContractVersion int                      `json:"contract_version" desc:"Changes only when an output field is renamed, removed, or changes type."`
	Conventions     []string                 `json:"conventions" desc:"The rules every command's output follows."`
	GlobalFlags     []FlagDoc                `json:"global_flags"`
	Selectors       []SelectorDoc            `json:"selectors" desc:"Accepted by every command whose selectors field is true."`
	ErrorCodes      []output.CodeInfo        `json:"error_codes"`
	ErrorSchema     schema.Schema            `json:"error_schema" desc:"JSON Schema of the failure document."`
	Commands        []CommandDoc             `json:"commands"`
	Definitions     map[string]schema.Schema `json:"definitions"`
}

// CommandSummary is one line of `qbt-ai schema --summary`.
type CommandSummary struct {
	Path         string `json:"path"`
	Summary      string `json:"summary"`
	Mutating     bool   `json:"mutating"`
	Confirmation string `json:"confirmation" enum:"never,bulk,always"`
}

// SchemaSummary is the output of `qbt-ai schema --summary`.
type SchemaSummary struct {
	Tool            string           `json:"tool"`
	Version         string           `json:"version"`
	ContractVersion int              `json:"contract_version"`
	Commands        []CommandSummary `json:"commands"`
	Next            string           `json:"next" desc:"How to get the details of one command."`
}

var conventions = []string{
	"Every command writes exactly one JSON object to stdout. Logs and warnings go to stderr.",
	"A document has an `error` key if and only if the command failed; the exit code equals error_codes[].exit_code for error.code.",
	"Sizes are integer bytes. Speeds and speed limits are integer bytes per second.",
	"Durations are integer seconds in fields ending in `_seconds`.",
	"Points in time are RFC 3339 UTC strings in fields ending in `_at`.",
	"`progress` and other fractions are numbers from 0 to 1.",
	"null means unknown, not applicable, or unlimited. qBittorrent's sentinel numbers (-1, -2, 8640000) never appear.",
	"Lists are always arrays, including when empty or single-element.",
	"Mutating commands accept --yes and --dry-run. --dry-run sends nothing and returns the same document with dry_run=true.",
	"Without the --yes it needs, a command changes nothing and fails with confirmation_required; error.details lists what would be affected.",
}

var envByFlag = map[string]string{
	"profile": "QBT_AI_PROFILE", "url": "QBT_AI_URL", "api-key": "QBT_AI_API_KEY",
	"api-key-file": "QBT_AI_API_KEY_FILE", "username": "QBT_AI_USERNAME",
	"password": "QBT_AI_PASSWORD", "password-file": "QBT_AI_PASSWORD_FILE",
	"timeout": "QBT_AI_TIMEOUT", "insecure": "QBT_AI_INSECURE", "config": "QBT_AI_CONFIG",
}

func flagDocs(fs *pflag.FlagSet, enums map[string][]string, skip map[string]bool) []FlagDoc {
	docs := []FlagDoc{}
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || skip[f.Name] || f.Name == "help" {
			return
		}
		d := FlagDoc{Name: "--" + f.Name, Description: f.Usage, Enum: enums[f.Name], Env: envByFlag[f.Name]}
		switch f.Value.Type() {
		case "bool":
			d.Type = "bool"
		case "int", "int64", "uint", "uint64":
			d.Type = "int"
		case "float64":
			d.Type = "float"
		case "stringSlice", "stringArray", "intSlice":
			d.Type = "list"
		default:
			d.Type = "string"
		}
		if def := f.DefValue; def != "" && def != "false" && def != "[]" && def != "0" {
			d.Default = def
		}
		docs = append(docs, d)
	})
	return docs
}

func selectorDocs() []SelectorDoc {
	return []SelectorDoc{
		{Selector: "<hash>...", Description: "One or more torrent hashes as positional arguments. Any unique prefix works. Naming torrents by hash is never a bulk operation."},
		{Selector: "--filter STATE", Enum: stateFilters, Description: "Torrents in the given state group."},
		{Selector: "--category NAME", Description: "Torrents in the category. An empty value selects uncategorized torrents. An unknown category is a not_found error."},
		{Selector: "--tag NAME", Description: "Torrents with the tag. An empty value selects untagged torrents. An unknown tag is a not_found error."},
		{Selector: "--name TEXT", Description: "Torrents whose name contains TEXT, case-insensitive."},
		{Selector: "--all", Description: "Every torrent. Cannot be combined with other selectors."},
	}
}

// buildSchema assembles the full schema document from the command tree.
func (a *app) buildSchema() *SchemaDoc {
	gen := schema.NewGenerator()
	doc := &SchemaDoc{
		Tool:            "qbt-ai",
		Version:         Version,
		ContractVersion: ContractVersion,
		Conventions:     conventions,
		GlobalFlags:     flagDocs(a.root.PersistentFlags(), nil, nil),
		Selectors:       selectorDocs(),
		ErrorCodes:      output.Codes,
		ErrorSchema:     gen.Ref(output.ErrorDocument{}),
		Commands:        []CommandDoc{},
	}
	// The action types are referenced from error details and are worth
	// having in every schema document.
	gen.Ref(model.TorrentAction{})
	gen.Ref(model.Action{})

	selectorFlagNames := map[string]bool{"filter": true, "category": true, "tag": true, "name": true, "all": true}
	for _, spec := range a.specs {
		cmd, _, err := a.root.Find(spec.parts())
		if err != nil || cmd == nil {
			continue
		}
		skip := map[string]bool{}
		if spec.Selectors {
			skip = selectorFlagNames
		}
		cd := CommandDoc{
			Path:         spec.Path,
			Summary:      spec.Summary,
			Description:  spec.Long,
			Args:         spec.Args,
			Flags:        flagDocs(cmd.LocalFlags(), spec.Enums, skip),
			Selectors:    spec.Selectors,
			Mutating:     spec.Mutating,
			Confirmation: string(spec.confirm()),
			MinVersion:   spec.minVersion(),
			Endpoints:    spec.Endpoints,
			Offline:      spec.Offline,
			Output:       gen.Ref(spec.Output),
			OutputNote:   spec.OutputNote,
			Examples:     spec.Examples,
		}
		for _, alt := range spec.AltOutputs {
			gen.Ref(alt)
		}
		if cd.Args == nil {
			cd.Args = []Arg{}
		}
		if cd.Endpoints == nil {
			cd.Endpoints = []string{}
		}
		if cd.Examples == nil {
			cd.Examples = []string{}
		}
		doc.Commands = append(doc.Commands, cd)
	}
	doc.Definitions = gen.Definitions
	return doc
}

// refsIn collects every definition name referenced from v, transitively.
func refsIn(v any, defs map[string]schema.Schema, seen map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if k == "$ref" {
				if s, ok := val.(string); ok {
					name := strings.TrimPrefix(s, "#/definitions/")
					if !seen[name] {
						seen[name] = true
						refsIn(defs[name], defs, seen)
					}
				}
				continue
			}
			refsIn(val, defs, seen)
		}
	case []any:
		for _, val := range t {
			refsIn(val, defs, seen)
		}
	}
}

var _ = register(func() []*Spec {
	return []*Spec{{
		Path:    "schema",
		Summary: "Describe commands, flags, output schemas, and error codes as JSON",
		Long: "With no arguments, prints the whole interface. With a command path (for example `schema torrent add`) or a " +
			"group (`schema torrent`), prints only those commands and the definitions they reference. With --summary, prints " +
			"only command paths and one-line summaries. This command needs no connection and no configuration.",
		Args:       []Arg{{Name: "command", Repeatable: true, Desc: "Command path or group to describe, for example `torrent add`"}},
		Offline:    true,
		Output:     SchemaDoc{},
		OutputNote: "With --summary the document is a SchemaSummary (see definitions) instead.",
		AltOutputs: []any{SchemaSummary{}},
		Examples: []string{
			"qbt-ai schema --summary",
			"qbt-ai schema torrent add",
			"qbt-ai schema torrent",
		},
		Flags: func(fs *pflag.FlagSet) {
			fs.Bool("summary", false, "Only command paths and one-line summaries")
		},
		Run: runSchema,
	}}
})

func runSchema(c *Ctx) (any, error) {
	a := c.app
	prefix := strings.Join(c.Args, " ")
	match := func(path string) bool {
		return prefix == "" || path == prefix || strings.HasPrefix(path, prefix+" ")
	}
	found := false
	for _, s := range a.specs {
		if match(s.Path) {
			found = true
			break
		}
	}
	if !found {
		return nil, output.Errorf(output.CodeInvalidArgument, "no command or group is named %q", prefix).
			WithDetail("groups", topLevelNames(a.root)).
			WithHint("Run `qbt-ai schema --summary` to list every command path. Top-level names: %s.", strings.Join(topLevelNames(a.root), ", "))
	}

	if c.Bool("summary") {
		sum := &SchemaSummary{
			Tool: "qbt-ai", Version: Version, ContractVersion: ContractVersion,
			Commands: []CommandSummary{},
			Next:     "Run `qbt-ai schema <path>` for the arguments, flags, and output schema of one command.",
		}
		for _, s := range a.specs {
			if match(s.Path) {
				sum.Commands = append(sum.Commands, CommandSummary{Path: s.Path, Summary: s.Summary, Mutating: s.Mutating, Confirmation: string(s.confirm())})
			}
		}
		return sum, nil
	}

	doc := a.buildSchema()
	if prefix == "" {
		return doc, nil
	}
	var cmds []CommandDoc
	for _, cd := range doc.Commands {
		if match(cd.Path) {
			cmds = append(cmds, cd)
		}
	}
	doc.Commands = cmds
	// Keep only the definitions these commands (and the error document)
	// reference, so a single-command schema stays small.
	seen := map[string]bool{}
	raw, _ := json.Marshal(struct {
		C []CommandDoc
		E schema.Schema
	}{cmds, doc.ErrorSchema})
	var generic any
	_ = json.Unmarshal(raw, &generic)
	allDefs := map[string]schema.Schema{}
	rawDefs, _ := json.Marshal(doc.Definitions)
	_ = json.Unmarshal(rawDefs, &allDefs)
	refsIn(generic, allDefs, seen)
	needsSelectors := false
	for _, cd := range cmds {
		if cd.Selectors {
			needsSelectors = true
		}
	}
	if !needsSelectors {
		doc.Selectors = []SelectorDoc{}
	}
	pruned := map[string]schema.Schema{}
	for name := range seen {
		if def, ok := doc.Definitions[name]; ok {
			pruned[name] = def
		}
	}
	doc.Definitions = pruned
	return doc, nil
}

func topLevelNames(root *cobra.Command) []string {
	names := subcommandNames(root)
	sort.Strings(names)
	return names
}
