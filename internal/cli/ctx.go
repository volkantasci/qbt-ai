package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/config"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// globals holds the values of the persistent flags.
type globals struct {
	configPath   string
	profile      string
	url          string
	apiKey       string
	apiKeyFile   string
	username     string
	password     string
	passwordFile string
	timeout      int
	insecure     bool
	human        bool
	verbose      bool
}

// Ctx is what a command's Run function receives.
type Ctx struct {
	context.Context
	Spec   *Spec
	Args   []string
	Flags  *pflag.FlagSet
	Stderr io.Writer

	app    *app
	cfg    *config.Resolved
	client *qbt.Client
}

// Config resolves the connection settings once per invocation.
func (c *Ctx) Config() (*config.Resolved, error) {
	if c.cfg != nil {
		return c.cfg, nil
	}
	cfg, err := config.Resolve(c.app.overrides(c.Flags))
	if err != nil {
		return nil, err
	}
	if warn := config.CheckPermissions(cfg.ConfigPath); warn != "" {
		fmt.Fprintln(c.Stderr, "warning: "+warn)
	}
	c.cfg = cfg
	return cfg, nil
}

// Client returns the API client, creating it on first use.
func (c *Ctx) Client() (*qbt.Client, error) {
	if c.client != nil {
		return c.client, nil
	}
	cfg, err := c.Config()
	if err != nil {
		return nil, err
	}
	opts := qbt.Options{
		BaseURL:   cfg.URL,
		APIKey:    cfg.APIKey,
		Username:  cfg.Username,
		Password:  cfg.Password,
		Timeout:   cfg.Timeout,
		Insecure:  cfg.Insecure,
		UserAgent: "qbt-ai/" + Version,
	}
	if c.app.g.verbose {
		opts.Logf = func(format string, args ...any) {
			fmt.Fprintf(c.Stderr, "qbt-ai: "+format+"\n", args...)
		}
	}
	c.client = qbt.New(opts)
	return c.client, nil
}

// close releases the client session, if one was opened.
func (c *Ctx) close() {
	if c.client != nil {
		// The command's context may already be cancelled; logging out is
		// still worth a short attempt.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Context), c.cfg.Timeout)
		defer cancel()
		c.client.Close(ctx)
	}
}

// Yes reports whether --yes was given.
func (c *Ctx) Yes() bool { return c.Bool("yes") }

// DryRun reports whether --dry-run was given.
func (c *Ctx) DryRun() bool { return c.Bool("dry-run") }

// Flag accessors. A flag that is not defined on the command reads as its
// zero value, which keeps shared helpers usable from every command.

func (c *Ctx) String(name string) string {
	v, _ := c.Flags.GetString(name)
	return v
}

func (c *Ctx) Bool(name string) bool {
	v, _ := c.Flags.GetBool(name)
	return v
}

func (c *Ctx) Int(name string) int {
	v, _ := c.Flags.GetInt(name)
	return v
}

func (c *Ctx) Int64(name string) int64 {
	v, _ := c.Flags.GetInt64(name)
	return v
}

func (c *Ctx) Float(name string) float64 {
	v, _ := c.Flags.GetFloat64(name)
	return v
}

// Strings returns a repeatable or comma-separated flag with blanks removed.
func (c *Ctx) Strings(name string) []string {
	v, _ := c.Flags.GetStringSlice(name)
	out := make([]string, 0, len(v))
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// StringArray returns a repeatable flag whose values may contain commas.
func (c *Ctx) StringArray(name string) []string {
	v, _ := c.Flags.GetStringArray(name)
	return v
}

// Changed reports whether the flag was set on the command line.
func (c *Ctx) Changed(name string) bool {
	f := c.Flags.Lookup(name)
	return f != nil && f.Changed
}

// preview is implemented by the action result types.
type preview interface {
	ConfirmMessage() string
	ConfirmDetails() map[string]any
	Finalize(dryRun bool)
}

// gate is the confirmation gate that every mutating command passes through
// before it sends anything. It returns stop=true when the command must
// return (doc, err) immediately: either a dry run, whose document is the
// preview itself, or a confirmation_required error that lists what would be
// affected. bulk says whether the targets came from a non-hash selector.
func (c *Ctx) gate(p preview, bulk bool) (doc any, err error, stop bool) {
	if c.DryRun() {
		p.Finalize(true)
		return p, nil, true
	}
	need := c.Spec.confirm() == ConfirmAlways || (c.Spec.confirm() == ConfirmBulk && bulk)
	if need && !c.Yes() {
		e := output.Errorf(output.CodeConfirmationRequired, "%s", p.ConfirmMessage()).
			WithHint("Nothing was changed. Show details to the user, then re-run the same command with --yes to proceed, or with --dry-run to preview without an error.")
		e.Details = p.ConfirmDetails()
		return nil, e, true
	}
	p.Finalize(false)
	return nil, nil, false
}

// invalid builds an invalid_argument error whose default hint points at the
// command's schema.
func (c *Ctx) invalid(format string, args ...any) *output.Error {
	return output.Errorf(output.CodeInvalidArgument, format, args...).
		WithHint("Run `qbt-ai schema %s` for the arguments and flags of this command.", c.Spec.Path)
}

// oneOf validates an enum-valued flag.
func (c *Ctx) oneOf(flag, value string, allowed []string) error {
	for _, a := range allowed {
		if a == value {
			return nil
		}
	}
	return output.Errorf(output.CodeInvalidArgument, "--%s must be one of %s, got %q", flag, strings.Join(allowed, ", "), value).
		WithDetail("allowed", allowed).
		WithHint("Use one of: %s.", strings.Join(allowed, ", "))
}

// jsonDecode decodes an API response body, reporting a mismatch as api_error.
func jsonDecode(endpoint string, body []byte, out any) error {
	if err := json.Unmarshal(body, out); err != nil {
		return output.Errorf(output.CodeAPIError, "%s returned a response that is not the expected JSON: %v", endpoint, err).
			WithDetail("endpoint", endpoint).
			WithHint("Retry once. If it persists, the server may be a qBittorrent version this tool does not know.")
	}
	return nil
}
