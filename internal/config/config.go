// Package config resolves connection settings from flags, QBT_AI_*
// environment variables, and named profiles in the config file, in that
// order of precedence. It never prompts: missing information is an error.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/volkantasci/qbt-ai/internal/output"
)

// EnvPrefix is the prefix of every environment variable the tool reads.
const EnvPrefix = "QBT_AI_"

// DefaultTimeout is the per-request timeout when none is configured.
const DefaultTimeout = 30 * time.Second

// Redacted replaces a secret wherever configuration is displayed.
const Redacted = "<redacted>"

// Profile is one qBittorrent instance in the config file.
type Profile struct {
	URL          string `toml:"url"`
	APIKey       string `toml:"api_key,omitempty"`
	APIKeyFile   string `toml:"api_key_file,omitempty"`
	Username     string `toml:"username,omitempty"`
	Password     string `toml:"password,omitempty"`
	PasswordFile string `toml:"password_file,omitempty"`
	Insecure     bool   `toml:"insecure,omitempty"`
	Timeout      int    `toml:"timeout,omitempty"`
}

// File is the on-disk configuration.
type File struct {
	DefaultProfile string             `toml:"default_profile,omitempty"`
	Profiles       map[string]Profile `toml:"profiles"`
}

// Overrides are the values given on the command line. Empty means "not set".
type Overrides struct {
	ConfigPath   string
	Profile      string
	URL          string
	APIKey       string
	APIKeyFile   string
	Username     string
	Password     string
	PasswordFile string
	Timeout      int
	Insecure     *bool
}

// Auth methods reported by Resolved.AuthMethod.
const (
	AuthAPIKey   = "api_key"
	AuthPassword = "password"
	AuthNone     = "none"
)

// Resolved is the effective configuration for one invocation.
type Resolved struct {
	ConfigPath string
	Profile    string
	URL        string
	APIKey     string
	Username   string
	Password   string
	Insecure   bool
	Timeout    time.Duration
	// AuthMethod is api_key, password, or none. "none" is valid: qBittorrent
	// can be set to skip authentication for localhost or trusted subnets.
	AuthMethod string
	// Sources records where each setting came from: flag, env, profile, or
	// default.
	Sources map[string]string
}

// DefaultPath returns the config file location: $XDG_CONFIG_HOME/qbt-ai or
// ~/.config/qbt-ai on Unix-like systems, %AppData%\qbt-ai on Windows.
func DefaultPath() (string, error) {
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "qbt-ai", "config.toml"), nil
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "qbt-ai", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "qbt-ai", "config.toml"), nil
}

// Path returns the config file path for the given override, falling back to
// QBT_AI_CONFIG and then the default location.
func Path(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if env := os.Getenv(EnvPrefix + "CONFIG"); env != "" {
		return env, nil
	}
	p, err := DefaultPath()
	if err != nil {
		return "", output.Errorf(output.CodeConfigError, "cannot determine the config file location: %v", err).
			WithHint("Pass --config PATH or set QBT_AI_CONFIG.")
	}
	return p, nil
}

// Load reads the config file. A missing file is not an error: it yields an
// empty configuration.
func Load(path string) (*File, error) {
	f := &File{Profiles: map[string]Profile{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, output.Errorf(output.CodeConfigError, "cannot read config file %s: %v", path, err).
			WithHint("Fix the file permissions or point --config at a readable file.")
	}
	md, err := toml.Decode(string(data), f)
	if err != nil {
		return nil, output.Errorf(output.CodeConfigError, "config file %s is not valid TOML: %v", path, err).
			WithHint("Fix the syntax error, or recreate the profile with `qbt-ai config set`.")
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return nil, output.Errorf(output.CodeConfigError, "config file %s has unknown keys: %s", path, strings.Join(keys, ", ")).
			WithHint("Valid profile keys: url, api_key, api_key_file, username, password, password_file, insecure, timeout.")
	}
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	return f, nil
}

// Save writes the config file atomically with mode 0600.
func Save(path string, f *File) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return output.Errorf(output.CodeConfigError, "cannot create config directory: %v", err).
			WithHint("Pass --config with a writable path.")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.toml")
	if err != nil {
		return output.Errorf(output.CodeConfigError, "cannot write config file: %v", err).
			WithHint("Pass --config with a writable path.")
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op once the file has been renamed into place
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return output.Errorf(output.CodeConfigError, "cannot set config file permissions: %v", err)
	}
	enc := toml.NewEncoder(tmp)
	if err := enc.Encode(f); err != nil {
		_ = tmp.Close()
		return output.Errorf(output.CodeInternal, "cannot encode config: %v", err)
	}
	if err := tmp.Close(); err != nil {
		return output.Errorf(output.CodeConfigError, "cannot write config file: %v", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return output.Errorf(output.CodeConfigError, "cannot replace config file: %v", err)
	}
	return nil
}

// ProfileNames returns the profile names in sorted order.
func (f *File) ProfileNames() []string {
	names := make([]string, 0, len(f.Profiles))
	for n := range f.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Precedence levels, highest wins.
const (
	levelNone = iota
	levelProfile
	levelEnv
	levelFlag
)

var levelNames = map[int]string{levelProfile: "profile", levelEnv: "env", levelFlag: "flag"}

type value struct {
	v     string
	level int
}

// pick returns the highest-precedence non-empty candidate. Candidates are
// given from highest to lowest precedence.
func pick(cands ...value) value {
	for _, c := range cands {
		if c.v != "" {
			return c
		}
	}
	return value{}
}

// Resolve merges flags, environment, and the selected profile.
func Resolve(o Overrides) (*Resolved, error) {
	path, err := Path(o.ConfigPath)
	if err != nil {
		return nil, err
	}
	file, err := Load(path)
	if err != nil {
		return nil, err
	}

	r := &Resolved{ConfigPath: path, Sources: map[string]string{}}

	// Profile selection.
	profName := pick(
		value{o.Profile, levelFlag},
		value{os.Getenv(EnvPrefix + "PROFILE"), levelEnv},
		value{file.DefaultProfile, levelProfile},
	)
	var prof Profile
	switch {
	case profName.v != "":
		p, ok := file.Profiles[profName.v]
		if !ok {
			e := output.Errorf(output.CodeConfigError, "profile %q is not defined in %s", profName.v, path).
				WithDetail("profiles", file.ProfileNames())
			if len(file.Profiles) == 0 {
				return nil, e.WithHint("No profiles exist yet. Create one with `qbt-ai config set %s --url URL --api-key-file PATH`.", profName.v)
			}
			return nil, e.WithHint("Use one of: %s. Or create it with `qbt-ai config set %s --url URL`.", strings.Join(file.ProfileNames(), ", "), profName.v)
		}
		prof = p
		r.Profile = profName.v
	case len(file.Profiles) == 1:
		// A single profile is unambiguous; use it without ceremony.
		for name, p := range file.Profiles {
			prof = p
			r.Profile = name
		}
	}

	// URL.
	u := pick(
		value{o.URL, levelFlag},
		value{os.Getenv(EnvPrefix + "URL"), levelEnv},
		value{prof.URL, levelProfile},
	)
	if u.v == "" {
		e := output.Errorf(output.CodeConfigError, "no qBittorrent URL is configured")
		if len(file.Profiles) > 1 {
			return nil, e.WithDetail("profiles", file.ProfileNames()).
				WithHint("Several profiles exist and none is the default. Pass --profile NAME (one of: %s) or run `qbt-ai config use NAME`.", strings.Join(file.ProfileNames(), ", "))
		}
		return nil, e.WithHint("Pass --url http://HOST:PORT, set QBT_AI_URL, or create a profile with `qbt-ai config set NAME --url URL`. Ask the user for the address; do not guess it.")
	}
	norm, err := NormalizeURL(u.v)
	if err != nil {
		return nil, err
	}
	r.URL = norm
	r.Sources["url"] = levelNames[u.level]

	// Credentials. A *_file setting counts as that credential at its level.
	apiKey, err := pickSecret("API key",
		secretCand{o.APIKey, o.APIKeyFile, levelFlag},
		secretCand{os.Getenv(EnvPrefix + "API_KEY"), os.Getenv(EnvPrefix + "API_KEY_FILE"), levelEnv},
		secretCand{prof.APIKey, prof.APIKeyFile, levelProfile},
	)
	if err != nil {
		return nil, err
	}
	password, err := pickSecret("password",
		secretCand{o.Password, o.PasswordFile, levelFlag},
		secretCand{os.Getenv(EnvPrefix + "PASSWORD"), os.Getenv(EnvPrefix + "PASSWORD_FILE"), levelEnv},
		secretCand{prof.Password, prof.PasswordFile, levelProfile},
	)
	if err != nil {
		return nil, err
	}
	username := pick(
		value{o.Username, levelFlag},
		value{os.Getenv(EnvPrefix + "USERNAME"), levelEnv},
		value{prof.Username, levelProfile},
	)

	// The API key wins unless a username was given at a strictly higher
	// precedence level (for example --username on top of a profile that
	// stores an API key).
	switch {
	case apiKey.v != "" && apiKey.level >= username.level:
		r.APIKey = apiKey.v
		r.AuthMethod = AuthAPIKey
		r.Sources["api_key"] = levelNames[apiKey.level]
	case username.v != "":
		if password.v == "" {
			return nil, output.Errorf(output.CodeConfigError, "username %q is configured but no password is", username.v).
				WithHint("Set QBT_AI_PASSWORD or QBT_AI_PASSWORD_FILE, or store it with `qbt-ai config set NAME --password-file PATH`. Ask the user; do not guess it.")
		}
		r.Username, r.Password = username.v, password.v
		r.AuthMethod = AuthPassword
		r.Sources["username"] = levelNames[username.level]
		r.Sources["password"] = levelNames[password.level]
	case password.v != "":
		return nil, output.Errorf(output.CodeConfigError, "a password is configured but no username is").
			WithHint("Set QBT_AI_USERNAME or pass --username.")
	default:
		r.AuthMethod = AuthNone
	}

	// Timeout.
	r.Timeout = DefaultTimeout
	r.Sources["timeout"] = "default"
	switch {
	case o.Timeout > 0:
		r.Timeout = time.Duration(o.Timeout) * time.Second
		r.Sources["timeout"] = "flag"
	case os.Getenv(EnvPrefix+"TIMEOUT") != "":
		raw := os.Getenv(EnvPrefix + "TIMEOUT")
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return nil, output.Errorf(output.CodeConfigError, "QBT_AI_TIMEOUT must be a positive number of seconds, got %q", raw).
				WithHint("Set QBT_AI_TIMEOUT to a value such as 30.")
		}
		r.Timeout = time.Duration(n) * time.Second
		r.Sources["timeout"] = "env"
	case prof.Timeout > 0:
		r.Timeout = time.Duration(prof.Timeout) * time.Second
		r.Sources["timeout"] = "profile"
	}

	// TLS verification.
	switch {
	case o.Insecure != nil:
		r.Insecure = *o.Insecure
	case os.Getenv(EnvPrefix+"INSECURE") != "":
		raw := os.Getenv(EnvPrefix + "INSECURE")
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, output.Errorf(output.CodeConfigError, "QBT_AI_INSECURE must be true or false, got %q", raw).
				WithHint("Set QBT_AI_INSECURE to true or false.")
		}
		r.Insecure = b
	default:
		r.Insecure = prof.Insecure
	}

	return r, nil
}

type secretCand struct {
	inline string
	file   string
	level  int
}

func pickSecret(what string, cands ...secretCand) (value, error) {
	for _, c := range cands {
		if c.inline != "" {
			return value{c.inline, c.level}, nil
		}
		if c.file != "" {
			data, err := os.ReadFile(c.file)
			if err != nil {
				return value{}, output.Errorf(output.CodeConfigError, "cannot read the %s file %s: %v", what, c.file, err).
					WithHint("Check that the file exists and is readable.")
			}
			s := strings.TrimSpace(string(data))
			if s == "" {
				return value{}, output.Errorf(output.CodeConfigError, "the %s file %s is empty", what, c.file).
					WithHint("Write the %s into the file.", what)
			}
			return value{s, c.level}, nil
		}
	}
	return value{}, nil
}

// NormalizeURL validates a WebUI base URL and strips a trailing slash and a
// trailing /api/v2, so that both the browser address and the API root work.
func NormalizeURL(raw string) (string, error) {
	bad := func(reason string) error {
		return output.Errorf(output.CodeConfigError, "invalid qBittorrent URL %q: %s", raw, reason).
			WithHint("Use the WebUI address, for example http://localhost:8080 or https://host.example/qbittorrent.")
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", bad(err.Error())
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", bad("the scheme must be http or https")
	}
	if u.Host == "" {
		return "", bad("the host is missing")
	}
	if u.User != nil {
		return "", bad("credentials in the URL are not supported; use --username and QBT_AI_PASSWORD")
	}
	u.RawQuery, u.Fragment = "", ""
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/api/v2")
	u.Path = strings.TrimRight(p, "/")
	return u.String(), nil
}

// CheckPermissions reports a warning when the config file is readable by
// group or others. It returns "" when the file is fine or does not exist.
func CheckPermissions(path string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Sprintf("config file %s is readable by other users (mode %04o); run `chmod 600 %s`", path, info.Mode().Perm(), path)
	}
	return ""
}
