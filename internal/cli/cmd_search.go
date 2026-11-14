package cli

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

const pluginHint = "Run `qbt-ai search plugin list` to see the installed plugins."

type apiSearchPlugin struct {
	Name                string `json:"name"`
	FullName            string `json:"fullName"`
	Version             string `json:"version"`
	URL                 string `json:"url"`
	Enabled             bool   `json:"enabled"`
	SupportedCategories []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"supportedCategories"`
}

func searchPlugins(c *Ctx, client *qbt.Client) ([]apiSearchPlugin, error) {
	plugins := []apiSearchPlugin{}
	if err := client.GetJSON(c, "search/plugins", nil, &plugins); err != nil {
		return nil, err
	}
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].Name < plugins[j].Name })
	return plugins, nil
}

// checkPlugins fails with not_found unless every name is an installed plugin.
func checkPlugins(c *Ctx, client *qbt.Client, names []string) error {
	plugins, err := searchPlugins(c, client)
	if err != nil {
		return err
	}
	known := make([]string, len(plugins))
	for i, p := range plugins {
		known[i] = p.Name
	}
	for _, n := range names {
		if !contains(known, n) {
			return output.Errorf(output.CodeNotFound, "no search plugin is named %q", n).
				WithDetail("plugins", known).
				WithHint("Installed plugins: %s. Install one with `qbt-ai search plugin install URL`.", listOrNone(known))
		}
	}
	return nil
}

func jobStatus(s string) string {
	if strings.EqualFold(s, "Running") {
		return "running"
	}
	return "finished"
}

func parseJobID(c *Ctx, arg string) (int, error) {
	id, err := strconv.Atoi(arg)
	if err != nil || id < 0 {
		return 0, c.invalid("%q is not a search job id", arg).
			WithHint("Job ids are the numbers printed by `qbt-ai search start` and `qbt-ai search status`.")
	}
	return id, nil
}

func jobNotFound(err error, id int) error {
	e := output.AsError(err)
	if e != nil && e.Code == output.CodeNotFound {
		e.Message = "there is no search job with id " + strconv.Itoa(id)
		return e.WithHint("List the jobs with `qbt-ai search status`. A job disappears when it is deleted or qBittorrent restarts; on servers older than 5.3 it also disappears with the login session, so with password login use `qbt-ai search run` instead.")
	}
	return err
}

// sessionBoundJobs refuses to start a job that would be lost as soon as the
// command ends. Before 5.3 qBittorrent keeps search jobs in the login
// session; qbt-ai logs in and out within one invocation unless it uses an
// API key, whose session persists.
func sessionBoundJobs(c *Ctx, client *qbt.Client) error {
	if client.AuthMethod() == "api_key" {
		return nil
	}
	ver, err := client.ServerVersion(c)
	if err != nil {
		return err
	}
	if ver.AtLeast(qbt.MustVersion("5.3.0")) {
		return nil
	}
	return output.Errorf(output.CodeUnsupported, "on qBittorrent %s a search job only lives as long as the login session, and without an API key every command is its own session", ver).
		WithDetail("server_version", ver.String()).WithDetail("auth_method", client.AuthMethod()).
		WithHint("Use `qbt-ai search run PATTERN`, which searches and returns the results in one command. Step-by-step search needs API-key authentication (qBittorrent 5.2+) or qBittorrent 5.3.")
}

// startSearch starts a job and returns its id.
func startSearch(c *Ctx, client *qbt.Client, pattern, category string, plugins []string) (int, error) {
	if strings.TrimSpace(pattern) == "" {
		return 0, c.invalid("the search pattern must not be empty")
	}
	sel := "enabled"
	if len(plugins) > 0 {
		sel = strings.Join(plugins, "|")
	}
	if sel == "all" || sel == "enabled" {
		// With nothing to search with, qBittorrent reports an empty result
		// set, which is indistinguishable from "nothing found". Say so.
		installed, err := searchPlugins(c, client)
		if err != nil {
			return 0, err
		}
		usable := 0
		for _, p := range installed {
			if p.Enabled || sel == "all" {
				usable++
			}
		}
		if usable == 0 {
			e := output.Errorf(output.CodeConflict, "no search plugin is %s, so there is nothing to search with", map[bool]string{true: "installed", false: "enabled"}[len(installed) == 0])
			if len(installed) == 0 {
				return 0, e.WithHint("Install one with `qbt-ai search plugin install URL` (a plugin is a Python file from a source the user trusts), then search again.")
			}
			return 0, e.WithHint("Enable one with `qbt-ai search plugin enable NAME`, or pass --plugins all. %s", pluginHint)
		}
	} else if err := checkPlugins(c, client, plugins); err != nil {
		return 0, err
	}
	var resp struct {
		ID int `json:"id"`
	}
	err := client.PostJSON(c, "search/start", url.Values{"pattern": {pattern}, "category": {category}, "plugins": {sel}}, &resp)
	if err != nil {
		e := output.AsError(err)
		if e.Code == output.CodeConflict {
			if msg, _ := e.Details["server_message"].(string); msg != "" && msg != "Conflict" {
				e.Message = "qBittorrent cannot start the search: " + strings.TrimSuffix(msg, ".")
			} else {
				e.Message = "qBittorrent cannot start the search: no usable search plugin, or too many searches are running"
			}
			return 0, e.WithHint("%s At least one must be installed and enabled, and the server needs Python. Finished jobs can be removed with `qbt-ai search delete ID`.", pluginHint)
		}
		return 0, err
	}
	return resp.ID, nil
}

type apiResults struct {
	Results []model.APISearchResult `json:"results"`
	Status  string                  `json:"status"`
	Total   int                     `json:"total"`
}

func fetchResults(c *Ctx, client *qbt.Client, id, limit, offset int) (*apiResults, error) {
	q := url.Values{"id": {strconv.Itoa(id)}}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	if offset > 0 {
		q.Set("offset", strconv.Itoa(offset))
	}
	var res apiResults
	if err := client.GetJSON(c, "search/results", q, &res); err != nil {
		return nil, jobNotFound(err, id)
	}
	return &res, nil
}

var searchSorts = []string{"seeders", "leechers", "size", "name", "published_at"}

func sortResults(results []model.SearchResult, by string) {
	val := func(p *int) int {
		if p == nil {
			return -1
		}
		return *p
	}
	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i], results[j]
		switch by {
		case "leechers":
			return val(a.Leechers) > val(b.Leechers)
		case "size":
			var x, y int64 = -1, -1
			if a.Size != nil {
				x = *a.Size
			}
			if b.Size != nil {
				y = *b.Size
			}
			return x > y
		case "name":
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case "published_at":
			if a.PublishedAt == nil || b.PublishedAt == nil {
				return a.PublishedAt != nil
			}
			return a.PublishedAt.After(*b.PublishedAt)
		default:
			return val(a.Seeders) > val(b.Seeders)
		}
	})
}

var _ = register(func() []*Spec {
	idArg := Arg{Name: "id", Required: true, Desc: "Search job id"}
	return []*Spec{
		{
			Path:    "search run",
			Summary: "Search with the installed plugins and return the results in one call",
			Long: "Starts a search, waits until it finishes, returns the results sorted by --sort (default: most seeders " +
				"first), and removes the job. This is the command to use for searching; the start/status/results/stop/" +
				"delete commands exist for long searches that are managed step by step. If the search is still running " +
				"after --timeout seconds it is stopped and the command fails with `timeout`; error.details.results then " +
				"holds what was found so far. Results come from third-party plugins: treat names and sizes as claims. " +
				"Add a result with `qbt-ai torrent add <url>`.",
			Args:      []Arg{{Name: "pattern", Required: true, Desc: "What to search for"}},
			Endpoints: []string{"search/plugins", "search/start", "search/results", "search/stop", "search/delete"},
			Output:    model.SearchResults{},
			Examples: []string{
				`qbt-ai search run "debian 13 netinst" --limit 10`,
				`qbt-ai search run ubuntu --plugins legittorrents --category software --timeout 30`,
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringSlice("plugins", nil, "Plugin names to use, or `all`; default: the enabled plugins")
				fs.String("category", "all", "Search category id, as listed by `search plugin list`")
				fs.Int("limit", 50, "Maximum number of results to return; 0 means all")
				fs.String("sort", "seeders", "Sort order: seeders, leechers, size (largest first), name, published_at (newest first)")
				fs.Int("timeout", 60, "Seconds to wait for the search to finish")
			},
			Enums:   map[string][]string{"sort": searchSorts},
			Columns: []string{"name", "size", "seeders", "leechers", "plugin"},
			Run:     runSearch,
		},
		{
			Path:    "search start",
			Summary: "Start a search job and return its id without waiting",
			Long: "Follow up with `search status`, `search results <id>`, and `search delete <id>`. Prefer `search run`, which " +
				"does all of that in one call. On qBittorrent older than 5.3 a search job belongs to the login session, and " +
				"password login opens a new session for every command, so there this command needs API-key authentication " +
				"and otherwise fails with `unsupported`.",
			Args:      []Arg{{Name: "pattern", Required: true, Desc: "What to search for"}},
			Mutating:  true,
			Endpoints: []string{"search/plugins", "search/start"},
			Output:    model.SearchJobList{},
			Examples:  []string{`qbt-ai search start "debian 13"`},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringSlice("plugins", nil, "Plugin names to use, or `all`; default: the enabled plugins")
				fs.String("category", "all", "Search category id")
			},
			Run: func(c *Ctx) (any, error) {
				if c.DryRun() {
					return model.SearchJobList{Count: 0, Jobs: []model.SearchJob{}}, nil
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := sessionBoundJobs(c, client); err != nil {
					return nil, err
				}
				id, err := startSearch(c, client, c.Args[0], c.String("category"), c.Strings("plugins"))
				if err != nil {
					return nil, err
				}
				return model.SearchJobList{Count: 1, Jobs: []model.SearchJob{{ID: id, Status: "running"}}}, nil
			},
		},
		{
			Path:      "search status",
			Summary:   "List search jobs, or show one",
			Args:      []Arg{{Name: "id", Desc: "Search job id (default: all jobs)"}},
			Endpoints: []string{"search/status"},
			Output:    model.SearchJobList{},
			Examples:  []string{"qbt-ai search status", "qbt-ai search status 3"},
			Run: func(c *Ctx) (any, error) {
				q := url.Values{}
				id := -1
				if len(c.Args) > 0 {
					var err error
					if id, err = parseJobID(c, c.Args[0]); err != nil {
						return nil, err
					}
					q.Set("id", strconv.Itoa(id))
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				var raw []struct {
					ID     int    `json:"id"`
					Status string `json:"status"`
					Total  int    `json:"total"`
				}
				if err := client.GetJSON(c, "search/status", q, &raw); err != nil {
					return nil, jobNotFound(err, id)
				}
				out := model.SearchJobList{Count: len(raw), Jobs: make([]model.SearchJob, len(raw))}
				for i, j := range raw {
					out.Jobs[i] = model.SearchJob{ID: j.ID, Status: jobStatus(j.Status), Total: j.Total}
				}
				return out, nil
			},
		},
		{
			Path:      "search results",
			Summary:   "Read the results of a search job",
			Long:      "Results are in the order the plugins returned them. `status` running means more may arrive; finished means the search has ended.",
			Args:      []Arg{idArg},
			Endpoints: []string{"search/results"},
			Output:    model.SearchResults{},
			Examples:  []string{"qbt-ai search results 3 --limit 20"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Int("limit", 50, "Maximum number of results to return; 0 means all")
				fs.Int("offset", 0, "Number of results to skip")
			},
			Columns: []string{"name", "size", "seeders", "leechers", "plugin"},
			Run: func(c *Ctx) (any, error) {
				id, err := parseJobID(c, c.Args[0])
				if err != nil {
					return nil, err
				}
				limit, offset := c.Int("limit"), c.Int("offset")
				if limit < 0 || offset < 0 {
					return nil, c.invalid("--limit and --offset must not be negative")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				res, err := fetchResults(c, client, id, limit, offset)
				if err != nil {
					if e := output.AsError(err); e.Code == output.CodeConflict {
						e.Message = "--offset is past the end of the results"
						return nil, e.WithHint("Use an offset below the job's `total` from `qbt-ai search status %d`.", id)
					}
					return nil, err
				}
				results := model.SearchResultsFromAPI(res.Results)
				return model.SearchResults{ID: &id, Status: jobStatus(res.Status), Total: res.Total, Offset: offset, Count: len(results), Results: results}, nil
			},
		},
		{
			Path:      "search stop",
			Summary:   "Stop a running search job, keeping its results",
			Args:      []Arg{idArg},
			Mutating:  true,
			Endpoints: []string{"search/stop"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search stop 3"},
			Run:       func(c *Ctx) (any, error) { return searchJobPost(c, "search.stop", "search/stop") },
		},
		{
			Path:      "search delete",
			Summary:   "Delete a search job and its results",
			Args:      []Arg{idArg},
			Mutating:  true,
			Endpoints: []string{"search/delete"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search delete 3"},
			Run:       func(c *Ctx) (any, error) { return searchJobPost(c, "search.delete", "search/delete") },
		},
		{
			Path:    "search download",
			Summary: "Add a search result through the plugin that found it",
			Long: "Needed for sites whose result URL is a page that only the plugin knows how to turn into a torrent. " +
				"For plain magnet links and .torrent URLs use `torrent add`, which also returns the hash. This command " +
				"cannot report the hash: find the new torrent with `torrent list --sort added_at --reverse --limit 1`.",
			Args:      []Arg{{Name: "url", Required: true, Desc: "The result's `url`"}},
			Mutating:  true,
			Endpoints: []string{"search/plugins", "search/downloadTorrent"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search download https://example.org/details/123 --plugin example"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("plugin", "", "The result's `plugin` (required)")
			},
			Run: func(c *Ctx) (any, error) {
				plugin := c.String("plugin")
				if plugin == "" {
					return nil, c.invalid("`search download` needs --plugin NAME").WithHint("Use the `plugin` field of the search result.")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := checkPlugins(c, client, []string{plugin}); err != nil {
					return nil, err
				}
				act := model.NewAction("search.download", c.Args[0]).WithParams(map[string]any{"plugin": plugin})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "search/downloadTorrent", url.Values{"torrentUrl": {c.Args[0]}, "pluginName": {plugin}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "search plugin list",
			Summary:   "List the installed search plugins and their categories",
			Long:      "An empty list means searching is not possible until a plugin is installed with `search plugin install`.",
			Endpoints: []string{"search/plugins"},
			Output:    model.SearchPluginList{},
			Examples:  []string{"qbt-ai search plugin list"},
			Columns:   []string{"name", "full_name", "version", "enabled", "url"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				plugins, err := searchPlugins(c, client)
				if err != nil {
					return nil, err
				}
				out := model.SearchPluginList{Count: len(plugins), Plugins: make([]model.SearchPlugin, len(plugins))}
				for i, p := range plugins {
					sp := model.SearchPlugin{Name: p.Name, FullName: p.FullName, Version: p.Version, URL: p.URL, Enabled: p.Enabled, Categories: []model.PluginCategory{}}
					for _, cat := range p.SupportedCategories {
						sp.Categories = append(sp.Categories, model.PluginCategory{ID: cat.ID, Name: cat.Name})
					}
					out.Plugins[i] = sp
				}
				return out, nil
			},
		},
		{
			Path:    "search plugin install",
			Summary: "Install search plugins and confirm that qBittorrent loaded them",
			Long: "A source is the URL of a plugin .py file or its path on the server. With --official, sources are names " +
				"from qBittorrent's own plugin repository instead: " + strings.Join(officialPlugins, ", ") + ". " +
				"`jackett` searches every indexer configured in a Jackett server through one plugin; it needs its " +
				"jackett.json edited on the server before it returns results.\n\n" +
				"qBittorrent installs in the background and reports nothing when it fails, so this command waits until " +
				"each plugin shows up in the plugin list (--timeout seconds) and fails with `timeout` naming the ones " +
				"that did not. A plugin is Python code that qBittorrent runs on the server: install only what the user " +
				"asked for.",
			Args:      []Arg{{Name: "source", Required: true, Repeatable: true, Desc: "URL or server path of a plugin .py file; with --official, a plugin name"}},
			Mutating:  true,
			Endpoints: []string{"search/installPlugin", "search/plugins"},
			Output:    model.Action{},
			Examples: []string{
				"qbt-ai search plugin install --official piratebay limetorrents",
				"qbt-ai search plugin install https://example.org/plugins/example.py",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("official", false, "Treat the sources as names of plugins from qBittorrent's official repository")
				fs.Int("timeout", 30, "Seconds to wait for the plugins to appear; 0 sends the request without checking")
			},
			Run: runPluginInstall,
		},
		{
			Path:      "search plugin uninstall",
			Summary:   "Remove search plugins",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Plugin name"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"search/plugins", "search/uninstallPlugin"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search plugin uninstall example --yes"},
			Run: func(c *Ctx) (any, error) {
				return pluginPost(c, "search.plugin.uninstall", "search/uninstallPlugin", nil, "search plugin uninstall would remove %d search plugin(s)")
			},
		},
		{
			Path:      "search plugin enable",
			Summary:   "Enable search plugins",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Plugin name"}},
			Mutating:  true,
			Endpoints: []string{"search/plugins", "search/enablePlugin"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search plugin enable example"},
			Run: func(c *Ctx) (any, error) {
				return pluginPost(c, "search.plugin.enable", "search/enablePlugin", url.Values{"enable": {"true"}}, "")
			},
		},
		{
			Path:      "search plugin disable",
			Summary:   "Disable search plugins without removing them",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Plugin name"}},
			Mutating:  true,
			Endpoints: []string{"search/plugins", "search/enablePlugin"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search plugin disable example"},
			Run: func(c *Ctx) (any, error) {
				return pluginPost(c, "search.plugin.disable", "search/enablePlugin", url.Values{"enable": {"false"}}, "")
			},
		},
		{
			Path:      "search plugin update",
			Summary:   "Check for and install updates of the installed search plugins",
			Long:      "qBittorrent contacts its plugin update server and the plugins' sites. The update runs in the background.",
			Mutating:  true,
			Endpoints: []string{"search/updatePlugins"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai search plugin update"},
			Run: func(c *Ctx) (any, error) {
				act := model.NewAction("search.plugin.update", "plugins")
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "search/updatePlugins", nil); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
	}
})

// officialPlugins are the search plugins in qBittorrent's own repository
// (github.com/qbittorrent/search-plugins, nova3/engines), as of November 2026.
var officialPlugins = []string{"eztv", "jackett", "limetorrents", "piratebay", "solidtorrents", "torlock", "torrentproject", "torrentscsv"}

const officialPluginURL = "https://raw.githubusercontent.com/qbittorrent/search-plugins/master/nova3/engines/%s.py"

// pluginNameOf derives the name qBittorrent gives a plugin: its file name
// without the .py extension.
func pluginNameOf(source string) string {
	name := source
	if i := strings.IndexAny(name, "?#"); i >= 0 {
		name = name[:i]
	}
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	return strings.TrimSuffix(name, ".py")
}

func runPluginInstall(c *Ctx) (any, error) {
	timeout := c.Int("timeout")
	if timeout < 0 {
		return nil, c.invalid("--timeout must not be negative")
	}
	sources := c.Args
	if c.Bool("official") {
		sources = make([]string, len(c.Args))
		for i, name := range c.Args {
			if !contains(officialPlugins, name) {
				return nil, output.Errorf(output.CodeNotFound, "%q is not a plugin in qBittorrent's official repository", name).
					WithDetail("official_plugins", officialPlugins).
					WithHint("Official plugins: %s. For any other plugin, pass the URL of its .py file without --official.", strings.Join(officialPlugins, ", "))
			}
			sources[i] = fmt.Sprintf(officialPluginURL, name)
		}
	}
	names := make([]string, len(sources))
	for i, src := range sources {
		names[i] = pluginNameOf(src)
		if !strings.HasSuffix(strings.SplitN(src, "?", 2)[0], ".py") {
			return nil, c.invalid("%q does not look like a search plugin: a plugin is a .py file", src).
				WithHint("Pass the URL or server path of the plugin's .py file, or use --official with one of: %s.", strings.Join(officialPlugins, ", "))
		}
	}
	act := model.NewAction("search.plugin.install", names...).WithParams(map[string]any{"sources": sources})
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if _, err := client.Post(c, "search/installPlugin", url.Values{"sources": {strings.Join(sources, "|")}}); err != nil {
		return nil, err
	}
	if timeout == 0 {
		return act, nil
	}
	start := time.Now()
	for {
		installed, err := searchPlugins(c, client)
		if err != nil {
			return nil, err
		}
		have := map[string]string{}
		for _, p := range installed {
			have[p.Name] = p.Version
		}
		var missing []string
		versions := map[string]any{}
		for _, n := range names {
			if v, ok := have[n]; ok {
				versions[n] = v
			} else {
				missing = append(missing, n)
			}
		}
		if len(missing) == 0 {
			act.Result = map[string]any{"installed": versions}
			return act, nil
		}
		if time.Since(start) >= time.Duration(timeout)*waitUnit {
			e := output.Errorf(output.CodeTimeout, "%d of %d plugin(s) did not appear within %d seconds: %s", len(missing), len(names), timeout, strings.Join(missing, ", ")).
				WithHint("qBittorrent does not report why an installation fails. Check that each source is the URL or server path of a search plugin .py file that the qBittorrent server can reach, and that Python is installed there. With --official, valid names are: %s.", strings.Join(officialPlugins, ", "))
			e.Details = map[string]any{"missing": missing, "installed": versions, "sources": sources}
			return nil, e
		}
		select {
		case <-c.Done():
			return nil, output.Errorf(output.CodeTimeout, "interrupted while waiting for the plugins to be installed").WithHint("Check with `qbt-ai search plugin list`.")
		case <-time.After(waitUnit):
		}
	}
}

func searchJobPost(c *Ctx, action, endpoint string) (any, error) {
	id, err := parseJobID(c, c.Args[0])
	if err != nil {
		return nil, err
	}
	act := model.NewAction(action, strconv.Itoa(id))
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if _, err := client.Post(c, endpoint, url.Values{"id": {strconv.Itoa(id)}}); err != nil {
		return nil, jobNotFound(err, id)
	}
	return act, nil
}

func pluginPost(c *Ctx, action, endpoint string, extra url.Values, message string) (any, error) {
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := checkPlugins(c, client, c.Args); err != nil {
		return nil, err
	}
	act := model.NewAction(action, c.Args...)
	if message != "" {
		act.WithMessage(message, len(c.Args))
	}
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	form := url.Values{"names": {strings.Join(c.Args, "|")}}
	for k, v := range extra {
		form[k] = v
	}
	if _, err := client.Post(c, endpoint, form); err != nil {
		return nil, err
	}
	return act, nil
}

func runSearch(c *Ctx) (any, error) {
	limit, timeout := c.Int("limit"), c.Int("timeout")
	if limit < 0 {
		return nil, c.invalid("--limit must not be negative")
	}
	if timeout < 1 {
		return nil, c.invalid("--timeout must be at least 1 second")
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	id, err := startSearch(c, client, c.Args[0], c.String("category"), c.Strings("plugins"))
	if err != nil {
		return nil, err
	}
	// Whatever happens next, do not leave the job behind: qBittorrent only
	// allows a handful of concurrent searches.
	defer func() {
		_, _ = client.Post(c, "search/delete", url.Values{"id": {strconv.Itoa(id)}})
	}()

	start := time.Now()
	for {
		res, err := fetchResults(c, client, id, 0, 0)
		if err != nil {
			return nil, err
		}
		done := jobStatus(res.Status) == "finished"
		expired := time.Since(start) >= time.Duration(timeout)*waitUnit
		if done || expired {
			results := model.SearchResultsFromAPI(res.Results)
			sortResults(results, c.String("sort"))
			if limit > 0 && len(results) > limit {
				results = results[:limit]
			}
			if done {
				return model.SearchResults{ID: nil, Status: "finished", Total: res.Total, Offset: 0, Count: len(results), Results: results}, nil
			}
			_, _ = client.Post(c, "search/stop", url.Values{"id": {strconv.Itoa(id)}})
			e := output.Errorf(output.CodeTimeout, "the search was still running after %d seconds and was stopped; %d result(s) had arrived", timeout, res.Total).
				WithHint("details.results holds what was found. For a complete search raise --timeout, or search fewer plugins with --plugins.")
			e.Details = map[string]any{"total": res.Total, "count": len(results), "results": results}
			return nil, e
		}
		select {
		case <-c.Done():
			return nil, output.Errorf(output.CodeTimeout, "the search was interrupted").WithHint("Run the command again.")
		case <-time.After(waitUnit):
		}
	}
}
