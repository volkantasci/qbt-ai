package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/config"
	"github.com/volkantasci/qbt-ai/internal/output"
)

// Version is the tool version, set at build time with -ldflags.
var Version = "dev"

// ContractVersion identifies the output contract. It changes only when a
// field is renamed, removed, or changes type.
const ContractVersion = 1

type app struct {
	stdout io.Writer
	stderr io.Writer
	g      globals
	exit   int
	root   *cobra.Command
	specs  []*Spec
}

// Run executes qbt-ai with the given arguments and returns the exit code.
// Stdout receives exactly one JSON document (or, with --human, text).
func Run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return RunContext(ctx, args, stdout, stderr)
}

// RunContext is Run with a caller-supplied context.
func RunContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	a := &app{stdout: stdout, stderr: stderr}
	a.build()
	a.root.SetArgs(args)
	a.root.SetOut(stdout)
	a.root.SetErr(stderr)
	if err := a.root.ExecuteContext(ctx); err != nil {
		// Cobra-level failures: unknown command, unknown flag, bad flag
		// value. Everything a command returns is handled in runSpec.
		human := false
		for _, arg := range args {
			if arg == "--human" {
				human = true
			}
		}
		a.g.human = human
		a.fail(usageError(err))
	}
	return a.exit
}

func usageError(err error) error {
	var known *output.Error
	if errors.As(err, &known) {
		return err
	}
	return output.Errorf(output.CodeInvalidArgument, "%s", err.Error()).
		WithHint("Run `qbt-ai schema --summary` to list commands, or `qbt-ai schema <command>` for one command's arguments and flags.")
}

func (a *app) fail(err error) {
	e := output.AsError(err)
	a.exit = output.ExitCode(e.Code)
	if a.g.human {
		fmt.Fprintf(a.stderr, "error [%s]: %s\n", e.Code, e.Message)
		if e.Hint != "" {
			fmt.Fprintf(a.stderr, "hint: %s\n", e.Hint)
		}
		if len(e.Details) > 0 {
			renderHumanDetails(a.stderr, e.Details)
		}
		return
	}
	output.WriteError(a.stdout, e)
}

func (a *app) build() {
	root := &cobra.Command{
		Use:           "qbt-ai",
		Short:         "Agent-first command-line client for qBittorrent 5.x",
		Long:          rootLong,
		Version:       Version,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return unknownCommand(cmd, args[0])
			}
			return output.Errorf(output.CodeInvalidArgument, "no command given").
				WithHint("Run `qbt-ai schema --summary` to list commands, or `qbt-ai --help` for a text overview.")
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetVersionTemplate("qbt-ai {{.Version}}\n")
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		path := strings.TrimPrefix(cmd.CommandPath(), "qbt-ai")
		path = strings.TrimSpace(path)
		e := output.Errorf(output.CodeInvalidArgument, "%s", err.Error())
		if path == "" {
			return e.WithHint("Run `qbt-ai schema --summary` to list commands and `qbt-ai schema <command>` for flags.")
		}
		return e.WithHint("Run `qbt-ai schema %s` for the flags this command accepts.", path)
	})

	pf := root.PersistentFlags()
	pf.SortFlags = false
	pf.StringVar(&a.g.profile, "profile", "", "Profile from the config file")
	pf.StringVar(&a.g.url, "url", "", "WebUI base URL, for example http://localhost:8080")
	pf.StringVar(&a.g.apiKey, "api-key", "", "API key (preferred; qBittorrent 5.2 or later)")
	pf.StringVar(&a.g.apiKeyFile, "api-key-file", "", "Read the API key from a file")
	pf.StringVar(&a.g.username, "username", "", "Username for password login")
	pf.StringVar(&a.g.password, "password", "", "Password (prefer QBT_AI_PASSWORD or --password-file; flags are visible in the process list)")
	pf.StringVar(&a.g.passwordFile, "password-file", "", "Read the password from a file")
	pf.IntVar(&a.g.timeout, "timeout", 0, "Per-request timeout in seconds (default 30)")
	pf.BoolVar(&a.g.insecure, "insecure", false, "Skip TLS certificate verification")
	pf.StringVar(&a.g.configPath, "config", "", "Config file (default ~/.config/qbt-ai/config.toml)")
	pf.BoolVar(&a.g.human, "human", false, "Table output for people instead of JSON")
	pf.BoolVar(&a.g.verbose, "verbose", false, "Log requests to stderr (credentials are never logged)")

	a.root = root
	a.specs = allSpecs()
	groups := map[string]*cobra.Command{"": root}
	for _, spec := range a.specs {
		parts := spec.parts()
		parent := root
		for i := 0; i < len(parts)-1; i++ {
			key := strings.Join(parts[:i+1], " ")
			g, ok := groups[key]
			if !ok {
				g = a.groupCommand(parts[i], key)
				parent.AddCommand(g)
				groups[key] = g
			}
			parent = g
		}
		parent.AddCommand(a.leafCommand(spec, parts[len(parts)-1]))
	}
}

const rootLong = `qbt-ai manages a qBittorrent 5.x instance through its WebUI API.

It is built for AI agents: every command prints exactly one JSON document on
stdout, errors are JSON with a stable code and a hint, nothing is ever asked
interactively, and destructive commands refuse to run without --yes.

Agents should read the interface from the tool itself:

  qbt-ai schema --summary        every command with a one-line summary
  qbt-ai schema torrent add      arguments, flags, and output schema of one command
  qbt-ai schema                  everything, including error codes

This --help text is the only output that is not JSON.`

func (a *app) groupCommand(name, key string) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: groupSummaries[key],
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return unknownCommand(cmd, args[0])
			}
			return output.Errorf(output.CodeInvalidArgument, "`%s` needs a subcommand", key).
				WithDetail("subcommands", subcommandNames(cmd)).
				WithHint("Use one of: %s. Run `qbt-ai schema %s` for details.", strings.Join(subcommandNames(cmd), ", "), key)
		},
	}
}

func subcommandNames(cmd *cobra.Command) []string {
	var names []string
	for _, sub := range cmd.Commands() {
		if sub.Name() != "help" && !sub.Hidden {
			names = append(names, sub.Name())
		}
	}
	sort.Strings(names)
	return names
}

func unknownCommand(cmd *cobra.Command, name string) error {
	path := strings.TrimSpace(strings.TrimPrefix(cmd.CommandPath(), "qbt-ai"))
	where := "qbt-ai"
	if path != "" {
		where = "qbt-ai " + path
	}
	e := output.Errorf(output.CodeInvalidArgument, "unknown command %q for `%s`", name, where).
		WithDetail("subcommands", subcommandNames(cmd))
	return e.WithHint("Use one of: %s. Run `qbt-ai schema --summary` for the whole command tree.", strings.Join(subcommandNames(cmd), ", "))
}

func (a *app) leafCommand(spec *Spec, name string) *cobra.Command {
	use := name
	for _, arg := range spec.Args {
		u := "<" + arg.Name + ">"
		if arg.Repeatable {
			u += "..."
		}
		if !arg.Required {
			u = "[" + u + "]"
		}
		use += " " + u
	}
	if spec.Selectors {
		use += " [<hash>...]"
	}
	long := spec.Summary + "."
	if spec.Long != "" {
		long += "\n\n" + spec.Long
	}
	cmd := &cobra.Command{
		Use:     use,
		Short:   spec.Summary,
		Long:    long,
		Example: strings.Join(spec.Examples, "\n"),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.runSpec(cmd, spec, args)
			return nil
		},
	}
	cmd.Flags().SortFlags = false
	if spec.Flags != nil {
		spec.Flags(cmd.Flags())
	}
	if spec.Selectors {
		addSelectorFlags(cmd.Flags())
	}
	if spec.Mutating {
		cmd.Flags().Bool("yes", false, "Confirm the operation. Required when `confirmation` is `always`, or `bulk` with a non-hash selector")
		cmd.Flags().Bool("dry-run", false, "Show what would be done without sending anything")
	}
	return cmd
}

// runSpec validates arguments, runs the command, and writes its one
// document. It never returns an error to cobra: the document and the exit
// code are the whole result.
func (a *app) runSpec(cmd *cobra.Command, spec *Spec, args []string) {
	ctx := &Ctx{
		Context: cmd.Context(),
		Spec:    spec,
		Args:    args,
		Flags:   cmd.Flags(),
		Stderr:  a.stderr,
		app:     a,
	}
	defer ctx.close()

	if err := checkArgs(spec, args); err != nil {
		a.fail(err)
		return
	}
	if err := checkEnums(ctx); err != nil {
		a.fail(err)
		return
	}
	doc, err := spec.Run(ctx)
	if err != nil {
		a.fail(err)
		return
	}
	if a.g.human {
		renderHuman(a.stdout, doc, spec.Columns)
		return
	}
	if err := output.WriteJSON(a.stdout, doc); err != nil {
		a.fail(output.Errorf(output.CodeInternal, "cannot encode the result: %v", err))
	}
}

func checkArgs(spec *Spec, args []string) error {
	hint := fmt.Sprintf("Run `qbt-ai schema %s` for the arguments of this command.", spec.Path)
	if spec.Selectors {
		return nil // every positional argument is a hash
	}
	required := 0
	repeatable := false
	names := make([]string, 0, len(spec.Args))
	for _, arg := range spec.Args {
		if arg.Required {
			required++
		}
		if arg.Repeatable {
			repeatable = true
		}
		names = append(names, "<"+arg.Name+">")
	}
	if len(args) < required {
		missing := spec.Args[len(args)]
		return output.Errorf(output.CodeInvalidArgument, "`%s` is missing the <%s> argument (%s)", spec.Path, missing.Name, missing.Desc).
			WithHint("Usage: qbt-ai %s %s. %s", spec.Path, strings.Join(names, " "), hint)
	}
	if len(args) > len(spec.Args) && !repeatable {
		if len(spec.Args) == 0 {
			return output.Errorf(output.CodeInvalidArgument, "`%s` takes no positional arguments, got %q", spec.Path, args[0]).WithHint("%s", hint)
		}
		return output.Errorf(output.CodeInvalidArgument, "`%s` takes %d positional argument(s), got %d", spec.Path, len(spec.Args), len(args)).
			WithHint("Usage: qbt-ai %s %s. Quote values that contain spaces. %s", spec.Path, strings.Join(names, " "), hint)
	}
	return nil
}

func checkEnums(c *Ctx) error {
	for flag, allowed := range c.Spec.Enums {
		f := c.Flags.Lookup(flag)
		if f == nil || !f.Changed {
			continue
		}
		values := []string{f.Value.String()}
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			values = sv.GetSlice()
		}
		for _, v := range values {
			if err := c.oneOf(flag, v, allowed); err != nil {
				return err
			}
		}
	}
	return nil
}

// overrides turns the persistent flags into config overrides.
func (a *app) overrides(fs *pflag.FlagSet) config.Overrides {
	o := config.Overrides{
		ConfigPath:   a.g.configPath,
		Profile:      a.g.profile,
		URL:          a.g.url,
		APIKey:       a.g.apiKey,
		APIKeyFile:   a.g.apiKeyFile,
		Username:     a.g.username,
		Password:     a.g.password,
		PasswordFile: a.g.passwordFile,
		Timeout:      a.g.timeout,
	}
	if f := a.root.PersistentFlags().Lookup("insecure"); f != nil && f.Changed {
		v := a.g.insecure
		o.Insecure = &v
	}
	return o
}
