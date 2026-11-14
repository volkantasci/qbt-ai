package cli

import (
	"encoding/json"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/config"
	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// isSecretKey reports whether a preference holds a credential.
func isSecretKey(key string) bool {
	k := strings.ToLower(key)
	return strings.Contains(k, "password") || strings.Contains(k, "api_key") || strings.Contains(k, "apikey") ||
		strings.HasSuffix(k, "_secret") || strings.HasSuffix(k, "_token")
}

// writeOnlyPrefs can be set but are never returned by app/preferences.
var writeOnlyPrefs = map[string]bool{"web_ui_password": true}

func setPreferences(c *Ctx, client *qbt.Client, prefs any) error {
	raw, err := json.Marshal(prefs)
	if err != nil {
		return output.Errorf(output.CodeInternal, "cannot encode preferences: %v", err)
	}
	_, err = client.Post(c, "app/setPreferences", url.Values{"json": {string(raw)}})
	return err
}

func getPreferences(c *Ctx, client *qbt.Client) (map[string]any, error) {
	prefs := map[string]any{}
	body, err := client.Get(c, "app/preferences", nil)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber() // keep integers exact
	if err := dec.Decode(&prefs); err != nil {
		return nil, jsonDecode("app/preferences", body, &prefs)
	}
	return prefs, nil
}

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:      "app info",
			Summary:   "Show qBittorrent's version, build libraries, start time, and default save path",
			Endpoints: []string{"app/version", "app/webapiVersion", "app/buildInfo", "app/processInfo", "app/defaultSavePath"},
			Output:    model.AppInfo{},
			Examples:  []string{"qbt-ai app info"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				ver, err := client.ServerVersion(c)
				if err != nil {
					return nil, err
				}
				api, err := client.WebAPIVersion(c)
				if err != nil {
					return nil, err
				}
				var build struct {
					Qt, Libtorrent, Boost, OpenSSL, Zlib, Platform string
					Bitness                                        int
				}
				if err := client.GetJSON(c, "app/buildInfo", nil, &build); err != nil {
					return nil, err
				}
				save, err := client.Get(c, "app/defaultSavePath", nil)
				if err != nil {
					return nil, err
				}
				info := model.AppInfo{
					AppVersion: ver.String(), WebAPIVersion: api,
					Build: model.BuildInfo{Qt: build.Qt, Libtorrent: build.Libtorrent, Boost: build.Boost, OpenSSL: build.OpenSSL,
						Zlib: build.Zlib, Bitness: build.Bitness, Platform: strOrNil(build.Platform)},
					DefaultSavePath: strings.TrimSpace(string(save)),
				}
				if ver.AtLeast(qbt.MustVersion("5.2.0")) {
					var proc struct {
						LaunchTime int64 `json:"launch_time"`
					}
					if err := client.GetJSON(c, "app/processInfo", nil, &proc); err != nil {
						return nil, err
					}
					if proc.LaunchTime > 0 {
						t := time.Unix(proc.LaunchTime, 0).UTC()
						info.LaunchedAt = &t
					}
				}
				return info, nil
			},
		},
		{
			Path:      "app shutdown",
			Summary:   "Shut qBittorrent down",
			Long:      "The server process exits. It cannot be started again through this tool: someone has to start it on the machine. Get the user's explicit approval first.",
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"app/shutdown"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai app shutdown --yes"},
			Run: func(c *Ctx) (any, error) {
				act := model.NewAction("app.shutdown", "qbittorrent").
					WithMessage("app shutdown would stop the qBittorrent process; it cannot be restarted with this tool")
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "app/shutdown", nil); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:    "app prefs get",
			Summary: "Read qBittorrent preferences",
			Long: "With no arguments, returns every preference (about 200 keys). Name the keys you need to keep the output " +
				"small. Keys and values are qBittorrent's own. Values that are credentials are redacted unless " +
				"--show-secrets is given. Frequently used keys: save_path, temp_path, temp_path_enabled, max_active_downloads, " +
				"max_active_torrents, queueing_enabled, max_ratio, max_ratio_enabled, max_seeding_time, listen_port, dht, pex, " +
				"lsd, rss_processing_enabled, rss_auto_downloading_enabled, auto_tmm_enabled, use_subcategories.",
			Args:      []Arg{{Name: "key", Repeatable: true, Desc: "Preference name"}},
			Endpoints: []string{"app/preferences"},
			Output:    model.Preferences{},
			Examples:  []string{"qbt-ai app prefs get save_path max_active_downloads", "qbt-ai app prefs get"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("show-secrets", false, "Do not redact passwords and keys")
			},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				prefs, err := getPreferences(c, client)
				if err != nil {
					return nil, err
				}
				out := model.Preferences{Preferences: map[string]any{}, Redacted: []string{}}
				keys := c.Args
				if len(keys) == 0 {
					keys = sortedKeys(prefs)
				}
				for _, k := range keys {
					v, ok := prefs[k]
					if !ok {
						return nil, unknownPref(k, prefs)
					}
					if isSecretKey(k) && !c.Bool("show-secrets") {
						if s, isStr := v.(string); !isStr || s != "" {
							v = config.Redacted
							out.Redacted = append(out.Redacted, k)
						}
					}
					out.Preferences[k] = v
				}
				out.Count = len(out.Preferences)
				return out, nil
			},
		},
		{
			Path:    "app prefs set",
			Summary: "Change qBittorrent preferences",
			Long: "Each argument is key=value. The value is read as JSON when it parses as JSON (true, 42, \"text\", " +
				"{\"a\":1}) and as plain text otherwise, so `save_path=/downloads` and `dht=false` both work. An unknown key " +
				"or a value of the wrong type is rejected before anything is sent (qBittorrent itself would ignore it " +
				"silently). Always needs --yes; the confirmation and --dry-run show each key's current and new value.",
			Args:      []Arg{{Name: "key=value", Required: true, Repeatable: true, Desc: "Preference assignment"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"app/preferences", "app/setPreferences"},
			Output:    model.Action{},
			Examples: []string{
				"qbt-ai app prefs set max_active_downloads=5 --dry-run",
				"qbt-ai app prefs set save_path=/downloads temp_path_enabled=true --yes",
			},
			Run: runPrefsSet,
		},
		{
			Path:       "app cookies list",
			Summary:    "List the cookies qBittorrent sends when it fetches .torrent files and RSS feeds",
			Long:       "Cookie values are session credentials for other sites and are redacted unless --show-secrets is given.",
			MinVersion: "5.1.0",
			Endpoints:  []string{"app/cookies"},
			Output:     model.CookieList{},
			Examples:   []string{"qbt-ai app cookies list"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("show-secrets", false, "Print cookie values instead of redacting them")
			},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.1.0", "`app cookies list`"); err != nil {
					return nil, err
				}
				cookies, err := readCookies(c, client)
				if err != nil {
					return nil, err
				}
				out := model.CookieList{Count: len(cookies), Cookies: make([]model.Cookie, len(cookies))}
				for i, ck := range cookies {
					m := model.Cookie{Name: ck.Name, Domain: ck.Domain, Path: ck.Path, Value: ck.Value}
					if !c.Bool("show-secrets") {
						m.Value = config.Redacted
					}
					if ck.ExpirationDate > 0 {
						t := time.Unix(ck.ExpirationDate, 0).UTC()
						m.ExpiresAt = &t
					}
					out.Cookies[i] = m
				}
				return out, nil
			},
		},
		{
			Path:    "app cookies set",
			Summary: "Replace the cookie list",
			Long: "Replaces every stored cookie with the contents of --file: a JSON array of objects with `name`, `domain`, " +
				"`path`, `value`, and optionally `expires_at` (RFC 3339). Use --clear to remove all cookies. This is how to " +
				"give qBittorrent a login for a private tracker's .torrent downloads.",
			Mutating:   true,
			Confirm:    ConfirmAlways,
			MinVersion: "5.1.0",
			Endpoints:  []string{"app/cookies", "app/setCookies"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai app cookies set --file cookies.json --yes", "qbt-ai app cookies set --clear --yes"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("file", "", "JSON file with the new cookie list")
				fs.Bool("clear", false, "Remove every cookie")
			},
			Run: runCookiesSet,
		},
		{
			Path:    "app api-key rotate",
			Summary: "Generate a new WebUI API key, replacing the current one",
			Long: "The old key stops working immediately. Exactly one of --save or --reveal is required, because a " +
				"rotated key that is neither stored nor shown would be lost. --save writes the new key into the active " +
				"profile (or into the file its api_key_file points at) and prints nothing secret. --reveal prints the key " +
				"in `result.api_key`; this is the only command that can output a credential.",
			Mutating:   true,
			Confirm:    ConfirmAlways,
			MinVersion: "5.2.0",
			Endpoints:  []string{"app/rotateAPIKey"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai app api-key rotate --save --yes", "qbt-ai app api-key rotate --reveal --yes"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("save", false, "Store the new key in the active profile")
				fs.Bool("reveal", false, "Print the new key in the result")
			},
			Run: runAPIKeyRotate,
		},
		{
			Path:       "app api-key delete",
			Summary:    "Delete the WebUI API key so that only username and password can log in",
			Long:       "If this profile authenticates with the API key, it stops working after this command. Make sure a username and password are available first.",
			Mutating:   true,
			Confirm:    ConfirmAlways,
			MinVersion: "5.2.0",
			Endpoints:  []string{"app/deleteAPIKey"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai app api-key delete --yes"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`app api-key delete`"); err != nil {
					return nil, err
				}
				msg := "app api-key delete would remove the WebUI API key"
				if client.AuthMethod() == config.AuthAPIKey {
					msg += "; this connection uses that key and will stop working"
				}
				act := model.NewAction("app.api_key.delete", "web_ui_api_key").WithMessage("%s", msg)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "app/deleteAPIKey", nil); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "app interfaces",
			Summary:   "List the server's network interfaces, optionally with the addresses of one",
			Long:      "Use the `id` of an interface as the value of the current_network_interface preference to bind qBittorrent to it (for example a VPN interface).",
			Endpoints: []string{"app/networkInterfaceList", "app/networkInterfaceAddressList"},
			Output:    model.InterfaceList{},
			Examples:  []string{"qbt-ai app interfaces", "qbt-ai app interfaces --addresses tun0"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("addresses", "", "Also list the IP addresses of this interface id")
			},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				var raw []struct{ Name, Value string }
				if err := client.GetJSON(c, "app/networkInterfaceList", nil, &raw); err != nil {
					return nil, err
				}
				out := model.InterfaceList{Count: len(raw), Interfaces: make([]model.NetInterface, len(raw))}
				known := false
				ids := make([]string, len(raw))
				for i, r := range raw {
					out.Interfaces[i] = model.NetInterface{Name: r.Name, ID: r.Value}
					ids[i] = r.Value
					known = known || r.Value == c.String("addresses")
				}
				if c.Changed("addresses") {
					if !known {
						return nil, output.Errorf(output.CodeNotFound, "the server has no network interface %q", c.String("addresses")).
							WithDetail("interfaces", ids).WithHint("Interface ids: %s.", listOrNone(ids))
					}
					addrs := []string{}
					if err := client.GetJSON(c, "app/networkInterfaceAddressList", url.Values{"iface": {c.String("addresses")}}, &addrs); err != nil {
						return nil, err
					}
					out.Addresses = &addrs
				}
				return out, nil
			},
		},
		{
			Path:      "app ls",
			Summary:   "List a directory on the qBittorrent server",
			Long:      "Shows what the server sees, which is what matters for save paths. The path must be absolute. Use it to find or verify a directory before `torrent move`, `torrent add --save-path`, or `category create --save-path`.",
			Args:      []Arg{{Name: "path", Required: true, Desc: "Absolute directory on the server"}},
			Endpoints: []string{"app/getDirectoryContent"},
			Output:    model.DirListing{},
			Examples:  []string{"qbt-ai app ls /downloads", "qbt-ai app ls /downloads --mode dirs"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("mode", "all", "What to list: all, dirs, or files")
			},
			Enums: map[string][]string{"mode": {"all", "dirs", "files"}},
			Run: func(c *Ctx) (any, error) {
				dir := c.Args[0]
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				out := model.DirListing{Path: dir, Entries: []model.DirEntry{}}
				modes := []string{"dirs", "files"}
				if m := c.String("mode"); m != "all" {
					modes = []string{m}
				}
				for _, mode := range modes {
					var paths []string
					if err := client.GetJSON(c, "app/getDirectoryContent", url.Values{"dirPath": {dir}, "mode": {mode}}, &paths); err != nil {
						e := output.AsError(err)
						switch e.Code {
						case output.CodeNotFound:
							e.Message = "the directory " + quote(dir) + " does not exist on the server"
							return nil, e.WithHint("List its parent with `qbt-ai app ls %s`. Paths are the server's, not this machine's.", path.Dir(strings.TrimRight(dir, "/")))
						case output.CodeInvalidArgument:
							return nil, e.WithHint("Pass an absolute path such as /downloads.")
						}
						return nil, err
					}
					sort.Strings(paths)
					typ := strings.TrimSuffix(mode, "s")
					for _, p := range paths {
						out.Entries = append(out.Entries, model.DirEntry{Path: p, Name: path.Base(p), Type: typ})
					}
				}
				out.Count = len(out.Entries)
				return out, nil
			},
		},
		{
			Path:       "app free-space",
			Summary:    "Show the free disk space at a path on the server",
			Long:       "`status` reports the free space of the default save path on every version; this command answers for any path.",
			Args:       []Arg{{Name: "path", Required: true, Desc: "Absolute path on the server"}},
			MinVersion: "5.3.0",
			Endpoints:  []string{"app/getFreeSpaceAtPath"},
			Output:     model.FreeSpace{},
			Examples:   []string{"qbt-ai app free-space /downloads"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.3.0", "`app free-space`"); err != nil {
					return nil, err
				}
				body, err := client.Get(c, "app/getFreeSpaceAtPath", url.Values{"path": {c.Args[0]}})
				if err != nil {
					return nil, err
				}
				n, err := strconv.ParseInt(strings.TrimSpace(string(body)), 10, 64)
				if err != nil || n < 0 {
					return nil, output.Errorf(output.CodeNotFound, "qBittorrent cannot determine the free space at %q", c.Args[0]).
						WithHint("The path probably does not exist on the server. Check it with `qbt-ai app ls %s`.", path.Dir(strings.TrimRight(c.Args[0], "/")))
				}
				return model.FreeSpace{Path: c.Args[0], FreeSpace: n}, nil
			},
		},
		{
			Path:      "app test-email",
			Summary:   "Send a test email with the configured notification settings",
			Long:      "Success means the request was accepted, not that the mail arrived; check `log main` for SMTP errors.",
			Mutating:  true,
			Endpoints: []string{"app/sendTestEmail"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai app test-email"},
			Run: func(c *Ctx) (any, error) {
				act := model.NewAction("app.test_email", "mail_notification")
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "app/sendTestEmail", nil); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:       "app clientdata get",
			Summary:    "Read the WebUI's client data store",
			Long:       "A key/value store that the WebUI uses for its own state. Useful only when a tool wants to share state through the server.",
			Args:       []Arg{{Name: "key", Repeatable: true, Desc: "Key to read (default: all)"}},
			MinVersion: "5.2.0",
			Endpoints:  []string{"clientdata/load"},
			Output:     model.ClientData{},
			Examples:   []string{"qbt-ai app clientdata get", "qbt-ai app clientdata get my_key"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`app clientdata get`"); err != nil {
					return nil, err
				}
				q := url.Values{}
				if len(c.Args) > 0 {
					keys, _ := json.Marshal(c.Args)
					q.Set("keys", string(keys))
				}
				data := map[string]any{}
				if err := client.GetJSON(c, "clientdata/load", q, &data); err != nil {
					return nil, err
				}
				return model.ClientData{Count: len(data), Data: data}, nil
			},
		},
		{
			Path:       "app clientdata set",
			Summary:    "Write keys to the WebUI's client data store",
			Long:       "Each argument is key=value with the value read as JSON when it parses as JSON, else as text. A value of null deletes the key.",
			Args:       []Arg{{Name: "key=value", Required: true, Repeatable: true, Desc: "Assignment"}},
			Mutating:   true,
			MinVersion: "5.2.0",
			Endpoints:  []string{"clientdata/store"},
			Output:     model.Action{},
			Examples:   []string{`qbt-ai app clientdata set my_key='{"a":1}'`},
			Run: func(c *Ctx) (any, error) {
				data := map[string]any{}
				var keys []string
				for _, a := range c.Args {
					k, v, err := parseAssignment(c, a)
					if err != nil {
						return nil, err
					}
					data[k] = v
					keys = append(keys, k)
				}
				act := model.NewAction("app.clientdata.set", keys...)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`app clientdata set`"); err != nil {
					return nil, err
				}
				raw, _ := json.Marshal(data)
				if _, err := client.Post(c, "clientdata/store", url.Values{"data": {string(raw)}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
	}
})

func unknownPref(key string, prefs map[string]any) error {
	var similar []string
	needle := strings.ToLower(key)
	for _, k := range sortedKeys(prefs) {
		for _, part := range strings.Split(needle, "_") {
			if len(part) >= 3 && strings.Contains(strings.ToLower(k), part) {
				similar = append(similar, k)
				break
			}
		}
	}
	if len(similar) > 15 {
		similar = similar[:15]
	}
	e := output.Errorf(output.CodeNotFound, "qBittorrent has no preference named %q", key).WithDetail("similar", similar)
	if len(similar) > 0 {
		return e.WithHint("Similar keys: %s. `qbt-ai app prefs get` lists all of them.", strings.Join(similar, ", "))
	}
	return e.WithHint("Run `qbt-ai app prefs get` to list every preference name.")
}

// parseAssignment splits key=value and reads the value as JSON when it is
// valid JSON, otherwise as a plain string.
func parseAssignment(c *Ctx, arg string) (string, any, error) {
	k, raw, ok := strings.Cut(arg, "=")
	k = strings.TrimSpace(k)
	if !ok || k == "" {
		return "", nil, c.invalid("%q is not a key=value assignment", arg).
			WithHint("Write each change as key=value, for example max_active_downloads=5 or save_path=/downloads.")
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil || dec.More() {
		return k, raw, nil
	}
	return k, v, nil
}

func jsonKind(v any) string {
	switch v.(type) {
	case bool:
		return "boolean"
	case json.Number, float64, int, int64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	case nil:
		return "null"
	}
	return "unknown"
}

func runPrefsSet(c *Ctx) (any, error) {
	want := map[string]any{}
	var order []string
	for _, a := range c.Args {
		k, v, err := parseAssignment(c, a)
		if err != nil {
			return nil, err
		}
		if _, dup := want[k]; !dup {
			order = append(order, k)
		}
		want[k] = v
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	cur, err := getPreferences(c, client)
	if err != nil {
		return nil, err
	}
	var changes []model.Change
	for _, k := range order {
		v := want[k]
		old, known := cur[k]
		if !known && !writeOnlyPrefs[k] {
			return nil, unknownPref(k, cur)
		}
		if known {
			// A number given for a text preference (for example a port in a
			// string field) is text; everything else must match in kind.
			if jsonKind(old) == "string" && jsonKind(v) == "number" {
				v = v.(json.Number).String()
				want[k] = v
			}
			if jsonKind(old) != jsonKind(v) && old != nil {
				return nil, output.Errorf(output.CodeInvalidArgument, "preference %s is a %s, but the given value %s is a %s", k, jsonKind(old), clipText(mustJSON(v), 60), jsonKind(v)).
					WithDetail("key", k).WithDetail("expected_type", jsonKind(old)).
					WithHint("Write booleans as true or false and numbers without quotes, for example %s=%s.", k, exampleFor(old))
			}
		}
		from, to := old, v
		if isSecretKey(k) {
			from, to = redactIfSet(old), config.Redacted
		}
		changes = append(changes, model.Change{Key: k, From: from, To: to})
	}
	act := model.NewAction("app.prefs.set").WithChanges(changes).
		WithMessage("app prefs set would change %d preference(s)", len(changes))
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	if err := setPreferences(c, client, want); err != nil {
		return nil, err
	}
	return act, nil
}

func redactIfSet(v any) any {
	if s, ok := v.(string); ok && s == "" {
		return ""
	}
	if v == nil {
		return nil
	}
	return config.Redacted
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func exampleFor(old any) string {
	switch jsonKind(old) {
	case "boolean":
		return "true"
	case "number":
		return "5"
	case "string":
		return "text"
	}
	return mustJSON(old)
}

type apiCookie struct {
	Name           string `json:"name"`
	Domain         string `json:"domain"`
	Path           string `json:"path"`
	Value          string `json:"value"`
	ExpirationDate int64  `json:"expirationDate"`
}

func readCookies(c *Ctx, client *qbt.Client) ([]apiCookie, error) {
	cookies := []apiCookie{}
	if err := client.GetJSON(c, "app/cookies", nil, &cookies); err != nil {
		return nil, err
	}
	return cookies, nil
}

func runCookiesSet(c *Ctx) (any, error) {
	file, clear := c.String("file"), c.Bool("clear")
	if (file == "") == !clear {
		return nil, c.invalid("`app cookies set` needs exactly one of --file FILE or --clear")
	}
	next := []apiCookie{}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, output.Errorf(output.CodeNotFound, "cannot read %s: %v", file, err).
				WithHint("Pass the path of a JSON file on this machine.")
		}
		var given []struct {
			Name, Domain, Path, Value string
			ExpiresAt                 *time.Time `json:"expires_at"`
		}
		if err := json.Unmarshal(data, &given); err != nil {
			return nil, c.invalid("%s is not a JSON array of cookies: %v", file, err).
				WithHint(`Expected: [{"name":"session","domain":"tracker.example","path":"/","value":"...","expires_at":"2027-01-01T00:00:00Z"}]`)
		}
		for i, g := range given {
			if g.Name == "" || g.Domain == "" {
				return nil, c.invalid("cookie #%d in %s needs a name and a domain", i+1, file)
			}
			ck := apiCookie{Name: g.Name, Domain: g.Domain, Path: g.Path, Value: g.Value}
			if ck.Path == "" {
				ck.Path = "/"
			}
			if g.ExpiresAt != nil {
				ck.ExpirationDate = g.ExpiresAt.Unix()
			}
			next = append(next, ck)
		}
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := client.Require(c, "5.1.0", "`app cookies set`"); err != nil {
		return nil, err
	}
	cur, err := readCookies(c, client)
	if err != nil {
		return nil, err
	}
	label := func(ck apiCookie) string { return ck.Domain + ck.Path + " " + ck.Name }
	items := make([]string, len(next))
	for i, ck := range next {
		items[i] = label(ck)
	}
	replaced := make([]string, len(cur))
	for i, ck := range cur {
		replaced[i] = label(ck)
	}
	act := model.NewAction("app.cookies.set", items...).
		WithParams(map[string]any{"replaced": replaced}).
		WithMessage("app cookies set would replace %d stored cookie(s) with %d", len(cur), len(next))
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	raw, _ := json.Marshal(next)
	if _, err := client.Post(c, "app/setCookies", url.Values{"cookies": {string(raw)}}); err != nil {
		return nil, err
	}
	return act, nil
}

func runAPIKeyRotate(c *Ctx) (any, error) {
	save, reveal := c.Bool("save"), c.Bool("reveal")
	if save == reveal {
		return nil, c.invalid("`app api-key rotate` needs exactly one of --save or --reveal").
			WithHint("--save stores the new key in the active profile without printing it. --reveal prints it once so the user can store it; ask the user which they want.")
	}
	cfg, err := c.Config()
	if err != nil {
		return nil, err
	}
	var file *config.File
	if save {
		if cfg.Profile == "" {
			return nil, output.Errorf(output.CodeConfigError, "--save needs a profile to store the key in, but this connection comes from flags or environment variables only").
				WithHint("Create a profile first with `qbt-ai config set NAME --url %s`, select it with --profile NAME, and rotate again; or use --reveal.", cfg.URL)
		}
		if file, err = config.Load(cfg.ConfigPath); err != nil {
			return nil, err
		}
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := client.Require(c, "5.2.0", "`app api-key rotate`"); err != nil {
		return nil, err
	}
	act := model.NewAction("app.api_key.rotate", "web_ui_api_key").
		WithParams(map[string]any{"save": save, "reveal": reveal}).
		WithMessage("app api-key rotate would replace the WebUI API key; the current key stops working at once")
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	var resp struct {
		APIKey string `json:"apiKey"`
	}
	if err := client.PostJSON(c, "app/rotateAPIKey", nil, &resp); err != nil {
		return nil, err
	}
	if resp.APIKey == "" {
		return nil, output.Errorf(output.CodeAPIError, "app/rotateAPIKey did not return a key").
			WithHint("Check the key in the WebUI under Options > WebUI.")
	}
	act.Result = map[string]any{}
	if reveal {
		act.Result["api_key"] = resp.APIKey
		return act, nil
	}
	prof := file.Profiles[cfg.Profile]
	if prof.APIKeyFile != "" {
		if err := os.WriteFile(prof.APIKeyFile, []byte(resp.APIKey+"\n"), 0o600); err != nil {
			// The key is already rotated: losing it now would lock the
			// profile out, so show it rather than fail silently.
			e := output.Errorf(output.CodeConfigError, "the key was rotated but could not be written to %s: %v", prof.APIKeyFile, err).
				WithHint("Store details.api_key yourself now; the old key no longer works.")
			e.Details = map[string]any{"api_key": resp.APIKey}
			return nil, e
		}
		act.Result["saved_to"] = prof.APIKeyFile
		return act, nil
	}
	prof.APIKey = resp.APIKey
	file.Profiles[cfg.Profile] = prof
	if err := config.Save(cfg.ConfigPath, file); err != nil {
		e := output.AsError(err)
		e.Message = "the key was rotated but the profile could not be saved: " + e.Message
		e.Hint = "Store details.api_key yourself now; the old key no longer works."
		e.Details = map[string]any{"api_key": resp.APIKey}
		return nil, e
	}
	act.Result["saved_to"] = "profile " + cfg.Profile + " in " + cfg.ConfigPath
	return act, nil
}
