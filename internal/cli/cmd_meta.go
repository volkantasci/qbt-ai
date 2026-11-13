package cli

import (
	"encoding/json"
	"os"
	"runtime"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/config"
	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:     "version",
			Summary:  "Print the qbt-ai version",
			Long:     "Reports the tool itself, not the server. For the qBittorrent version use `status`.",
			Offline:  true,
			Output:   model.VersionInfo{},
			Examples: []string{"qbt-ai version"},
			Run: func(c *Ctx) (any, error) {
				return model.VersionInfo{
					Tool: "qbt-ai", Version: Version, ContractVersion: ContractVersion,
					GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
					MinServer: BaselineVersion,
				}, nil
			},
		},
		{
			Path:    "status",
			Summary: "Check that qBittorrent is reachable and authenticated, and summarize what it is doing",
			Long: "Run this first. Success means the URL and credentials work. A failure is reported with the code " +
				"`config_error`, `unreachable`, `auth_failed`, or `forbidden`, and a hint that says what to fix.",
			Endpoints: []string{"app/version", "app/webapiVersion", "sync/maindata"},
			Output:    model.Status{},
			Examples:  []string{"qbt-ai status", "qbt-ai status --profile seedbox"},
			Run:       runStatus,
		},
		{
			Path:     "config path",
			Summary:  "Print where the config file is",
			Offline:  true,
			Output:   model.ConfigPath{},
			Examples: []string{"qbt-ai config path"},
			Run: func(c *Ctx) (any, error) {
				path, err := config.Path(c.app.g.configPath)
				if err != nil {
					return nil, err
				}
				_, statErr := os.Stat(path)
				return model.ConfigPath{ConfigPath: path, ConfigExists: statErr == nil}, nil
			},
		},
		{
			Path:    "config show",
			Summary: "Show the profiles and the connection the current settings resolve to, with secrets redacted",
			Long: "Never prints a credential. `effective` is the connection that would be used right now, after applying " +
				"flags, QBT_AI_* environment variables, and the selected profile. It does not contact the server; use " +
				"`status` to test the connection.",
			Offline:  true,
			Output:   model.ConfigInfo{},
			Examples: []string{"qbt-ai config show"},
			Run:      runConfigShow,
		},
		{
			Path:    "config set",
			Summary: "Create or update a connection profile",
			Long: "Writes the values of the global connection flags (--url, --api-key, --api-key-file, --username, " +
				"--password, --password-file, --insecure, --timeout) into the named profile. Flags that are not given keep " +
				"their stored value. Prefer --api-key-file or --password-file: the profile then stores the path, not the " +
				"secret. The first profile created becomes the default. The file is written with mode 0600.",
			Args:     []Arg{{Name: "profile", Required: true, Desc: "Profile name, for example `home`"}},
			Offline:  true,
			Mutating: true,
			Output:   model.Action{},
			Examples: []string{
				"qbt-ai config set home --url http://localhost:8080 --api-key-file ~/.config/qbt-ai/home.key",
				"qbt-ai config set seedbox --url https://box.example.com/qbt --username admin --password-file /run/secrets/qbt --default",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("default", false, "Make this the default profile")
				fs.Bool("clear-credentials", false, "Remove stored credentials from the profile before applying the given ones")
			},
			Run: runConfigSet,
		},
		{
			Path:     "config remove",
			Summary:  "Delete a connection profile",
			Args:     []Arg{{Name: "profile", Required: true, Desc: "Profile name"}},
			Offline:  true,
			Mutating: true,
			Confirm:  ConfirmAlways,
			Output:   model.Action{},
			Examples: []string{"qbt-ai config remove seedbox --yes"},
			Run:      runConfigRemove,
		},
		{
			Path:     "config use",
			Summary:  "Set the default profile",
			Args:     []Arg{{Name: "profile", Required: true, Desc: "Profile name"}},
			Offline:  true,
			Mutating: true,
			Output:   model.Action{},
			Examples: []string{"qbt-ai config use seedbox"},
			Run:      runConfigUse,
		},
	}
})

func positive(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func runStatus(c *Ctx) (any, error) {
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	cfg := c.cfg
	ver, err := client.ServerVersion(c)
	if err != nil {
		return nil, err
	}
	if !ver.AtLeast(qbt.MustVersion(BaselineVersion)) {
		return nil, output.Errorf(output.CodeUnsupported, "this server runs qBittorrent %s; qbt-ai needs %s or later", ver, BaselineVersion).
			WithDetail("server_version", ver.String()).WithDetail("required_version", BaselineVersion).
			WithHint("Tell the user that qBittorrent must be upgraded to 5.0 or later. The 4.x API uses different endpoints.")
	}
	api, err := client.WebAPIVersion(c)
	if err != nil {
		return nil, err
	}
	md, err := client.SyncMainData(c, 0)
	if err != nil {
		return nil, err
	}
	var ss qbt.ServerState
	if len(md.ServerState) > 0 {
		if err := json.Unmarshal(md.ServerState, &ss); err != nil {
			return nil, output.Errorf(output.CodeAPIError, "sync/maindata returned an unexpected server_state: %v", err)
		}
	}
	return model.Status{
		Reachable:        true,
		Authenticated:    true,
		Profile:          strOrNil(cfg.Profile),
		URL:              cfg.URL,
		AuthMethod:       cfg.AuthMethod,
		AppVersion:       ver.String(),
		WebAPIVersion:    api,
		ConnectionStatus: ss.ConnectionStatus,
		DHTNodes:         ss.DHTNodes,
		DLSpeed:          ss.DLInfoSpeed,
		UPSpeed:          ss.UPInfoSpeed,
		DLLimit:          positive(ss.DLRateLimit),
		UPLimit:          positive(ss.UPRateLimit),
		AltSpeedEnabled:  ss.UseAltSpeedLimits,
		SessionPaused:    ss.SessionPaused,
		QueueingEnabled:  ss.Queueing,
		FreeSpace:        ss.FreeSpaceOnDisk,
		TorrentCount:     len(md.Torrents),
	}, nil
}

func profileInfo(name string, p config.Profile, isDefault bool) model.ProfileInfo {
	info := model.ProfileInfo{
		Name:         name,
		URL:          p.URL,
		AuthMethod:   config.AuthNone,
		Username:     strOrNil(p.Username),
		APIKeyFile:   strOrNil(p.APIKeyFile),
		PasswordFile: strOrNil(p.PasswordFile),
		Insecure:     p.Insecure,
		Default:      isDefault,
	}
	if p.APIKey != "" {
		r := config.Redacted
		info.APIKey = &r
	}
	if p.Password != "" {
		r := config.Redacted
		info.Password = &r
	}
	switch {
	case p.APIKey != "" || p.APIKeyFile != "":
		info.AuthMethod = config.AuthAPIKey
	case p.Username != "":
		info.AuthMethod = config.AuthPassword
	}
	if p.Timeout > 0 {
		t := p.Timeout
		info.TimeoutSeconds = &t
	}
	return info
}

func runConfigShow(c *Ctx) (any, error) {
	path, err := config.Path(c.app.g.configPath)
	if err != nil {
		return nil, err
	}
	file, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	_, statErr := os.Stat(path)
	info := model.ConfigInfo{
		ConfigPath:     path,
		ConfigExists:   statErr == nil,
		DefaultProfile: strOrNil(file.DefaultProfile),
		Profiles:       []model.ProfileInfo{},
	}
	for _, name := range file.ProfileNames() {
		isDefault := name == file.DefaultProfile || (file.DefaultProfile == "" && len(file.Profiles) == 1)
		info.Profiles = append(info.Profiles, profileInfo(name, file.Profiles[name], isDefault))
	}
	cfg, err := c.Config()
	if err != nil {
		e := output.AsError(err)
		info.Problem, info.ProblemHint = &e.Message, &e.Hint
		return info, nil
	}
	info.Effective = &model.EffectiveConfig{
		Profile:        strOrNil(cfg.Profile),
		URL:            cfg.URL,
		AuthMethod:     cfg.AuthMethod,
		Username:       strOrNil(cfg.Username),
		Insecure:       cfg.Insecure,
		TimeoutSeconds: int(cfg.Timeout.Seconds()),
		Sources:        cfg.Sources,
	}
	return info, nil
}

func validProfileName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func runConfigSet(c *Ctx) (any, error) {
	name := c.Args[0]
	if !validProfileName(name) {
		return nil, c.invalid("profile name %q is not valid; use letters, digits, '-' and '_'", name)
	}
	path, err := config.Path(c.app.g.configPath)
	if err != nil {
		return nil, err
	}
	file, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	g := c.app.g
	prof, existed := file.Profiles[name]
	changed := []string{}
	pf := c.app.root.PersistentFlags()
	set := func(flag string) bool { f := pf.Lookup(flag); return f != nil && f.Changed }

	if c.Bool("clear-credentials") {
		prof.APIKey, prof.APIKeyFile, prof.Username, prof.Password, prof.PasswordFile = "", "", "", "", ""
		changed = append(changed, "credentials cleared")
	}
	if set("url") {
		norm, err := config.NormalizeURL(g.url)
		if err != nil {
			return nil, err
		}
		prof.URL = norm
		changed = append(changed, "url")
	}
	if set("api-key") {
		prof.APIKey, prof.APIKeyFile = g.apiKey, ""
		changed = append(changed, "api_key")
	}
	if set("api-key-file") {
		prof.APIKeyFile, prof.APIKey = g.apiKeyFile, ""
		changed = append(changed, "api_key_file")
	}
	if set("username") {
		prof.Username = g.username
		changed = append(changed, "username")
	}
	if set("password") {
		prof.Password, prof.PasswordFile = g.password, ""
		changed = append(changed, "password")
	}
	if set("password-file") {
		prof.PasswordFile, prof.Password = g.passwordFile, ""
		changed = append(changed, "password_file")
	}
	if set("insecure") {
		prof.Insecure = g.insecure
		changed = append(changed, "insecure")
	}
	if set("timeout") {
		if g.timeout <= 0 {
			return nil, c.invalid("--timeout must be a positive number of seconds")
		}
		prof.Timeout = g.timeout
		changed = append(changed, "timeout")
	}
	if prof.URL == "" {
		return nil, output.Errorf(output.CodeInvalidArgument, "profile %q needs a URL", name).
			WithHint("Add --url http://HOST:PORT. Ask the user for the WebUI address; do not guess it.")
	}
	makeDefault := c.Bool("default") || len(file.Profiles) == 0 || (len(file.Profiles) == 1 && existed && file.DefaultProfile == "")
	if len(changed) == 0 && !c.Bool("default") {
		return nil, c.invalid("nothing to set for profile %q", name).
			WithHint("Pass at least one of --url, --api-key-file, --api-key, --username, --password-file, --password, --insecure, --timeout, --default.")
	}

	act := model.NewAction("config.set", name).WithParams(map[string]any{
		"fields":  changed,
		"created": !existed,
		"default": makeDefault,
	})
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	file.Profiles[name] = prof
	if makeDefault {
		file.DefaultProfile = name
	}
	if err := config.Save(path, file); err != nil {
		return nil, err
	}
	act.Result = map[string]any{"config_path": path}
	return act, nil
}

func runConfigRemove(c *Ctx) (any, error) {
	name := c.Args[0]
	path, err := config.Path(c.app.g.configPath)
	if err != nil {
		return nil, err
	}
	file, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	if _, ok := file.Profiles[name]; !ok {
		return nil, output.Errorf(output.CodeNotFound, "profile %q does not exist", name).
			WithDetail("profiles", file.ProfileNames()).
			WithHint("Existing profiles: %s. Run `qbt-ai config show` for details.", listOrNone(file.ProfileNames()))
	}
	act := model.NewAction("config.remove", name).
		WithMessage("config remove would delete profile %q from %s", name, path)
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	delete(file.Profiles, name)
	if file.DefaultProfile == name {
		file.DefaultProfile = ""
	}
	if err := config.Save(path, file); err != nil {
		return nil, err
	}
	return act, nil
}

func runConfigUse(c *Ctx) (any, error) {
	name := c.Args[0]
	path, err := config.Path(c.app.g.configPath)
	if err != nil {
		return nil, err
	}
	file, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	if _, ok := file.Profiles[name]; !ok {
		return nil, output.Errorf(output.CodeNotFound, "profile %q does not exist", name).
			WithDetail("profiles", file.ProfileNames()).
			WithHint("Existing profiles: %s. Create one with `qbt-ai config set NAME --url URL`.", listOrNone(file.ProfileNames()))
	}
	act := model.NewAction("config.use", name).WithChanges([]model.Change{{Key: "default_profile", From: strOrNil(file.DefaultProfile), To: name}})
	act.Items = []string{name}
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	file.DefaultProfile = name
	if err := config.Save(path, file); err != nil {
		return nil, err
	}
	return act, nil
}
