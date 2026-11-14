package cli

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

const rssListHint = "Run `qbt-ai rss list` to see the feeds and folders with their paths."

func rssItems(c *Ctx, client *qbt.Client, withData bool) ([]model.RSSItem, error) {
	tree := map[string]json.RawMessage{}
	q := url.Values{}
	if withData {
		q.Set("withData", "true")
	}
	if err := client.GetJSON(c, "rss/items", q, &tree); err != nil {
		return nil, err
	}
	return model.FlattenRSS(tree, withData), nil
}

// rssItem finds an item by path, or fails with not_found listing the paths.
func rssItem(c *Ctx, client *qbt.Client, path string, wantType string) (*model.RSSItem, []model.RSSItem, error) {
	items, err := rssItems(c, client, false)
	if err != nil {
		return nil, nil, err
	}
	paths := make([]string, 0, len(items))
	for i := range items {
		if wantType == "" || items[i].Type == wantType {
			paths = append(paths, items[i].Path)
		}
		if items[i].Path == path {
			if wantType != "" && items[i].Type != wantType {
				return nil, nil, output.Errorf(output.CodeInvalidArgument, "%q is a %s, but this command needs a %s", path, items[i].Type, wantType).
					WithHint("%s", rssListHint)
			}
			return &items[i], items, nil
		}
	}
	what := "RSS item"
	if wantType != "" {
		what = "RSS " + wantType
	}
	return nil, nil, output.Errorf(output.CodeNotFound, "no %s has the path %q", what, path).
		WithDetail("paths", paths).
		WithHint("Existing paths: %s. Paths are case-sensitive and use a backslash between folders. %s", listOrNone(paths), rssListHint)
}

func rssPrefs(c *Ctx, client *qbt.Client) (processing, auto bool, err error) {
	var prefs struct {
		Processing bool `json:"rss_processing_enabled"`
		Auto       bool `json:"rss_auto_downloading_enabled"`
	}
	if err := client.GetJSON(c, "app/preferences", nil, &prefs); err != nil {
		return false, false, err
	}
	return prefs.Processing, prefs.Auto, nil
}

func rssRules(c *Ctx, client *qbt.Client) (map[string]map[string]any, error) {
	rules := map[string]map[string]any{}
	if err := client.GetJSON(c, "rss/rules", nil, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func ruleNotFound(name string, rules map[string]map[string]any) error {
	names := sortedKeys(rules)
	return output.Errorf(output.CodeNotFound, "no RSS rule is named %q", name).
		WithDetail("rules", names).
		WithHint("Existing rules: %s. Rule names are case-sensitive.", listOrNone(names))
}

var _ = register(func() []*Spec {
	pathArg := Arg{Name: "path", Required: true, Desc: "Path of the feed or folder as printed by `rss list`"}
	return []*Spec{
		{
			Path:    "rss list",
			Summary: "List RSS feeds and folders, optionally with their articles",
			Long: "`processing_enabled` and `auto_downloading_enabled` come from the preferences: feeds are only fetched " +
				"while the first is true, and rules only download while the second is true. Turn them on with " +
				"`qbt-ai app prefs set rss_processing_enabled=true rss_auto_downloading_enabled=true --yes`. " +
				"With --with-articles each feed carries its articles and `has_error`, which tells whether the last fetch failed.",
			Endpoints: []string{"rss/items", "app/preferences"},
			Output:    model.RSSList{},
			Examples:  []string{"qbt-ai rss list", "qbt-ai rss list --with-articles"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("with-articles", false, "Include each feed's articles, counts, and fetch status")
			},
			Columns: []string{"path", "type", "url", "article_count", "unread_count", "has_error"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				items, err := rssItems(c, client, c.Bool("with-articles"))
				if err != nil {
					return nil, err
				}
				processing, auto, err := rssPrefs(c, client)
				if err != nil {
					return nil, err
				}
				return model.RSSList{ProcessingEnabled: processing, AutoDownloadingEnabled: auto, Count: len(items), Items: items}, nil
			},
		},
		{
			Path:    "rss feed add",
			Summary: "Subscribe to an RSS feed",
			Long: "--path is the name the feed gets in the RSS tree (default: its URL); put it in a folder with " +
				"`Folder\\Name`. The feed is fetched in the background: check `has_error` and the articles with " +
				"`rss list --with-articles` a few seconds later. Feeds are only fetched while `rss_processing_enabled` is true.",
			Args:      []Arg{{Name: "url", Required: true, Desc: "Feed URL"}},
			Mutating:  true,
			Endpoints: []string{"rss/addFeed"},
			Output:    model.Action{},
			Examples:  []string{`qbt-ai rss feed add https://example.org/feed.xml --path Linux`},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("path", "", "Name or path of the feed in the RSS tree (default: the URL)")
				fs.Int("refresh-interval", 0, "Seconds between fetches of this feed; 0 uses the global interval (qBittorrent 5.2+)")
			},
			Run: func(c *Ctx) (any, error) {
				feedURL := c.Args[0]
				if u, err := url.Parse(feedURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
					return nil, c.invalid("%q is not an http(s) feed URL", feedURL)
				}
				path := c.String("path")
				name := path
				if name == "" {
					name = feedURL
				}
				form := url.Values{"url": {feedURL}, "path": {path}}
				params := map[string]any{"url": feedURL}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if c.Changed("refresh-interval") {
					if c.Int("refresh-interval") < 0 {
						return nil, c.invalid("--refresh-interval must not be negative")
					}
					if err := client.Require(c, "5.2.0", "`rss feed add --refresh-interval`"); err != nil {
						return nil, err
					}
					form.Set("refreshInterval", strconv.Itoa(c.Int("refresh-interval")))
					params["refresh_interval_seconds"] = c.Int("refresh-interval")
				}
				act := model.NewAction("rss.feed.add", name).WithParams(params)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "rss/addFeed", form); err != nil {
					return nil, rssConflict(err)
				}
				return act, nil
			},
		},
		{
			Path:      "rss feed set-url",
			Summary:   "Change the URL of a feed",
			Args:      []Arg{pathArg, {Name: "url", Required: true, Desc: "New feed URL"}},
			Mutating:  true,
			Endpoints: []string{"rss/items", "rss/setFeedURL"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss feed set-url Linux https://example.org/new-feed.xml"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				item, _, err := rssItem(c, client, c.Args[0], "feed")
				if err != nil {
					return nil, err
				}
				act := model.NewAction("rss.feed.set_url", item.Path).WithChanges([]model.Change{{Key: "url", From: item.URL, To: c.Args[1]}})
				act.Items, act.Count = []string{item.Path}, 1
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "rss/setFeedURL", url.Values{"path": {item.Path}, "url": {c.Args[1]}}); err != nil {
					return nil, rssConflict(err)
				}
				return act, nil
			},
		},
		{
			Path:       "rss feed set-interval",
			Summary:    "Set how often one feed is fetched",
			Args:       []Arg{pathArg, {Name: "seconds", Required: true, Desc: "Seconds between fetches; 0 uses the global interval"}},
			Mutating:   true,
			MinVersion: "5.2.0",
			Endpoints:  []string{"rss/items", "rss/setFeedRefreshInterval"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai rss feed set-interval Linux 900"},
			Run: func(c *Ctx) (any, error) {
				secs, err := strconv.Atoi(c.Args[1])
				if err != nil || secs < 0 {
					return nil, c.invalid("the interval must be a non-negative number of seconds, got %q", c.Args[1])
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`rss feed set-interval`"); err != nil {
					return nil, err
				}
				item, _, err := rssItem(c, client, c.Args[0], "feed")
				if err != nil {
					return nil, err
				}
				act := model.NewAction("rss.feed.set_interval", item.Path).WithParams(map[string]any{"refresh_interval_seconds": secs})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "rss/setFeedRefreshInterval", url.Values{"path": {item.Path}, "refreshInterval": {strconv.Itoa(secs)}}); err != nil {
					return nil, rssConflict(err)
				}
				return act, nil
			},
		},
		{
			Path:      "rss folder add",
			Summary:   "Create a folder in the RSS tree",
			Args:      []Arg{{Name: "path", Required: true, Desc: "Folder path; nest with a backslash, the parent must exist"}},
			Mutating:  true,
			Endpoints: []string{"rss/addFolder"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss folder add Shows"},
			Run: func(c *Ctx) (any, error) {
				act := model.NewAction("rss.folder.add", c.Args[0])
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "rss/addFolder", url.Values{"path": {c.Args[0]}}); err != nil {
					return nil, rssConflict(err)
				}
				return act, nil
			},
		},
		{
			Path:      "rss move",
			Summary:   "Move or rename a feed or folder",
			Long:      "The destination is the item's complete new path, including its name.",
			Args:      []Arg{pathArg, {Name: "dest-path", Required: true, Desc: "New full path of the item"}},
			Mutating:  true,
			Endpoints: []string{"rss/items", "rss/moveItem"},
			Output:    model.Action{},
			Examples:  []string{`qbt-ai rss move Linux 'Shows\Linux'`},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				item, _, err := rssItem(c, client, c.Args[0], "")
				if err != nil {
					return nil, err
				}
				act := model.NewAction("rss.move", item.Path).WithChanges([]model.Change{{Key: "path", From: item.Path, To: c.Args[1]}})
				act.Items, act.Count = []string{item.Path}, 1
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "rss/moveItem", url.Values{"itemPath": {item.Path}, "destPath": {c.Args[1]}}); err != nil {
					return nil, rssConflict(err)
				}
				return act, nil
			},
		},
		{
			Path:      "rss remove",
			Summary:   "Delete a feed, or a folder with everything in it",
			Long:      "Rules that reference a removed feed stay but no longer match anything. Torrents already downloaded are not touched.",
			Args:      []Arg{pathArg},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"rss/items", "rss/removeItem"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss remove Linux --dry-run", "qbt-ai rss remove Linux --yes"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				item, all, err := rssItem(c, client, c.Args[0], "")
				if err != nil {
					return nil, err
				}
				removed := []string{item.Path}
				for _, other := range all {
					if strings.HasPrefix(other.Path, item.Path+model.RSSPathSeparator) {
						removed = append(removed, other.Path)
					}
				}
				act := model.NewAction("rss.remove", removed...).
					WithMessage("rss remove would delete the %s %q and %d item(s) inside it", item.Type, item.Path, len(removed)-1)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "rss/removeItem", url.Values{"path": {item.Path}}); err != nil {
					return nil, rssConflict(err)
				}
				return act, nil
			},
		},
		{
			Path:      "rss refresh",
			Summary:   "Fetch a feed (or every feed in a folder) now",
			Long:      "The fetch runs in the background; read the result with `rss list --with-articles` a few seconds later.",
			Args:      []Arg{pathArg},
			Mutating:  true,
			Endpoints: []string{"rss/items", "rss/refreshItem"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss refresh Linux"},
			Run: func(c *Ctx) (any, error) {
				return rssItemPost(c, "rss.refresh", "rss/refreshItem", nil)
			},
		},
		{
			Path:      "rss mark-read",
			Summary:   "Mark a feed's articles (or one article) as read",
			Args:      []Arg{pathArg},
			Mutating:  true,
			Endpoints: []string{"rss/items", "rss/markAsRead"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss mark-read Linux", "qbt-ai rss mark-read Linux --article guid-1"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("article", "", "Only this article id (from `rss list --with-articles`)")
			},
			Run: func(c *Ctx) (any, error) {
				extra := url.Values{}
				if c.Changed("article") {
					extra.Set("articleId", c.String("article"))
				}
				return rssItemPost(c, "rss.mark_read", "rss/markAsRead", extra)
			},
		},
		{
			Path:      "rss rule list",
			Summary:   "List RSS auto-download rules",
			Long:      "Rules only download while `auto_downloading_enabled` is true. A rule with an empty `affected_feeds` never matches.",
			Endpoints: []string{"rss/rules", "app/preferences"},
			Output:    model.RSSRuleList{},
			Examples:  []string{"qbt-ai rss rule list"},
			Columns:   []string{"name", "enabled", "must_contain", "must_not_contain", "category", "last_match_at"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				rules, err := rssRules(c, client)
				if err != nil {
					return nil, err
				}
				_, auto, err := rssPrefs(c, client)
				if err != nil {
					return nil, err
				}
				out := model.RSSRuleList{AutoDownloadingEnabled: auto, Rules: []model.RSSRule{}}
				for _, name := range sortedKeys(rules) {
					out.Rules = append(out.Rules, model.RuleFromAPI(name, rules[name]))
				}
				out.Count = len(out.Rules)
				return out, nil
			},
		},
		{
			Path:    "rss rule set",
			Summary: "Create an RSS auto-download rule, or change an existing one",
			Long: "If the rule exists, only the properties given as flags change; otherwise it is created (enabled unless " +
				"--enabled false). --feed names the feeds the rule watches, by path or URL; a rule without feeds never " +
				"matches. --must-contain uses qBittorrent's syntax: words are ANDed, `|` separates alternatives, `*` and `?` " +
				"are wildcards; with --regex true it is a regular expression. Check what a rule would catch with " +
				"`rss rule matches <name>` before relying on it; create the rule with --enabled false to check it " +
				"without downloading. Rules only download while the preference `rss_auto_downloading_enabled` is true. " +
				"A category's save path is only used when the server adds torrents with automatic management " +
				"(preference `auto_tmm_enabled`); give --save-path to decide where the files go regardless. The result's " +
				"`changes` lists each property with its old and new value.",
			Args:      []Arg{{Name: "name", Required: true, Desc: "Rule name"}},
			Mutating:  true,
			Endpoints: []string{"rss/rules", "rss/items", "rss/setRule"},
			Output:    model.Action{},
			Examples: []string{
				`qbt-ai rss rule set ubuntu --must-contain "Ubuntu*amd64" --feed Linux --category linux`,
				"qbt-ai rss rule set ubuntu --enabled false",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("must-contain", "", "Titles must match this")
				fs.String("must-not-contain", "", "Titles must not match this")
				fs.String("regex", "", "Treat the two patterns as regular expressions: true or false")
				fs.String("episode-filter", "", "Episode filter, for example 1x01-;")
				fs.String("smart-filter", "", "Skip episodes already downloaded: true or false")
				fs.StringArray("feed", nil, "Feed to watch, by path or URL (repeatable; replaces the rule's feed list)")
				fs.String("category", "", "Category for the downloaded torrents")
				fs.String("save-path", "", "Save path for the downloaded torrents")
				fs.String("add-stopped", "", "Add the torrents stopped: true or false")
				fs.StringSlice("tags", nil, "Tags for the downloaded torrents")
				fs.Int("ignore-days", 0, "After a match, ignore further matches for this many days")
				fs.String("enabled", "", "Enable or disable the rule: true or false")
				fs.String("from-json", "", "Read a complete rule definition in qBittorrent's own format from this file instead of using the flags")
			},
			Enums: map[string][]string{"regex": boolValues, "smart-filter": boolValues, "add-stopped": boolValues, "enabled": boolValues},
			Run:   runRuleSet,
		},
		{
			Path:      "rss rule rename",
			Summary:   "Rename an RSS rule",
			Args:      []Arg{{Name: "name", Required: true, Desc: "Current rule name"}, {Name: "new-name", Required: true, Desc: "New rule name"}},
			Mutating:  true,
			Endpoints: []string{"rss/rules", "rss/renameRule"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss rule rename ubuntu ubuntu-lts"},
			Run: func(c *Ctx) (any, error) {
				return ruleCopy(c, "rss.rule.rename", "rss/renameRule", "ruleName", "newRuleName", "")
			},
		},
		{
			Path:       "rss rule clone",
			Summary:    "Copy an RSS rule under a new name",
			Args:       []Arg{{Name: "name", Required: true, Desc: "Rule to copy"}, {Name: "new-name", Required: true, Desc: "Name of the copy"}},
			Mutating:   true,
			MinVersion: "5.3.0",
			Endpoints:  []string{"rss/rules", "rss/cloneRule"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai rss rule clone ubuntu debian"},
			Run: func(c *Ctx) (any, error) {
				return ruleCopy(c, "rss.rule.clone", "rss/cloneRule", "sourceName", "cloneName", "5.3.0")
			},
		},
		{
			Path:      "rss rule remove",
			Summary:   "Delete RSS rules",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Rule name"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"rss/rules", "rss/removeRule"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai rss rule remove ubuntu --yes"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				rules, err := rssRules(c, client)
				if err != nil {
					return nil, err
				}
				for _, name := range c.Args {
					if _, ok := rules[name]; !ok {
						return nil, ruleNotFound(name, rules)
					}
				}
				act := model.NewAction("rss.rule.remove", c.Args...).
					WithMessage("rss rule remove would delete %d auto-download rule(s)", len(c.Args))
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				for _, name := range c.Args {
					if _, err := client.Post(c, "rss/removeRule", url.Values{"ruleName": {name}}); err != nil {
						return nil, err
					}
				}
				return act, nil
			},
		},
		{
			Path:      "rss rule matches",
			Summary:   "Show which current articles a rule matches",
			Long:      "Only articles already fetched are tested; run `rss refresh` first for fresh results. An empty result for a rule that should match usually means the rule has no feeds, or the feed has not been fetched.",
			Args:      []Arg{{Name: "name", Required: true, Desc: "Rule name"}},
			Endpoints: []string{"rss/rules", "rss/matchingArticles"},
			Output:    model.RSSRuleMatches{},
			Examples:  []string{"qbt-ai rss rule matches ubuntu"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				rules, err := rssRules(c, client)
				if err != nil {
					return nil, err
				}
				if _, ok := rules[c.Args[0]]; !ok {
					return nil, ruleNotFound(c.Args[0], rules)
				}
				raw := map[string][]string{}
				if err := client.GetJSON(c, "rss/matchingArticles", url.Values{"ruleName": {c.Args[0]}}, &raw); err != nil {
					return nil, err
				}
				out := model.RSSRuleMatches{Rule: c.Args[0], Feeds: []model.RSSFeedMatches{}}
				for _, feed := range sortedKeys(raw) {
					out.Feeds = append(out.Feeds, model.RSSFeedMatches{Feed: feed, Articles: raw[feed]})
					out.Count += len(raw[feed])
				}
				return out, nil
			},
		},
		{
			Path:       "rss rule export",
			Summary:    "Save every RSS rule to a local JSON file",
			Long:       "The file is in qBittorrent's own rule format and can be loaded back with `rss rule import`.",
			MinVersion: "5.3.0",
			Endpoints:  []string{"rss/exportRules"},
			Output:     model.FileWritten{},
			Examples:   []string{"qbt-ai rss rule export --output rules.json"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("output", "", "Local file to write (required)")
				fs.Bool("overwrite", false, "Replace the file if it already exists")
			},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.3.0", "`rss rule export`"); err != nil {
					return nil, err
				}
				return downloadToFile(c, "rss.rule.export", "rss/exportRules", nil, nil, nil, nil, client)
			},
		},
		{
			Path:       "rss rule import",
			Summary:    "Load RSS rules from a JSON file made by `rss rule export`",
			Long:       "Rules in the file replace existing rules of the same name; other rules are kept.",
			Mutating:   true,
			Confirm:    ConfirmAlways,
			MinVersion: "5.3.0",
			Endpoints:  []string{"rss/rules", "rss/importRules"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai rss rule import --file rules.json --dry-run", "qbt-ai rss rule import --file rules.json --yes"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("file", "", "Rules file to import (required)")
			},
			Run: func(c *Ctx) (any, error) {
				file := c.String("file")
				if file == "" {
					return nil, c.invalid("`rss rule import` needs --file FILE")
				}
				data, err := os.ReadFile(file)
				if err != nil {
					return nil, output.Errorf(output.CodeNotFound, "cannot read %s: %v", file, err).
						WithHint("Pass the path of a rules file on this machine.")
				}
				incoming := map[string]json.RawMessage{}
				if err := json.Unmarshal(data, &incoming); err != nil {
					return nil, c.invalid("%s is not a rules file: %v", file, err).
						WithHint("The file must be a JSON object of rule name to definition, as written by `qbt-ai rss rule export`.")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.3.0", "`rss rule import`"); err != nil {
					return nil, err
				}
				existing, err := rssRules(c, client)
				if err != nil {
					return nil, err
				}
				names := sortedKeys(incoming)
				overwritten := []string{}
				for _, n := range names {
					if _, ok := existing[n]; ok {
						overwritten = append(overwritten, n)
					}
				}
				act := model.NewAction("rss.rule.import", names...).
					WithParams(map[string]any{"overwritten": overwritten}).
					WithMessage("rss rule import would load %d rule(s) and overwrite %d existing one(s)", len(names), len(overwritten))
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				upload := qbt.Upload{Field: "rules", Filename: filepath.Base(file), Data: data}
				if _, err := client.PostMultipart(c, "rss/importRules", nil, []qbt.Upload{upload}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
	}
})

// rssConflict rewrites the API's conflict, whose text is already specific,
// into an error with a useful hint.
func rssConflict(err error) error {
	e := output.AsError(err)
	if e == nil || e.Code != output.CodeConflict {
		return err
	}
	if msg, _ := e.Details["server_message"].(string); msg != "" {
		e.Message = strings.TrimSuffix(msg, ".")
	}
	return e.WithHint("%s Folders in a path are separated by a backslash and the parent folder must exist.", rssListHint)
}

// rssItemPost validates the path, then posts it as itemPath. The API
// ignores unknown paths silently, which would look like success.
func rssItemPost(c *Ctx, action, endpoint string, extra url.Values) (any, error) {
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	item, _, err := rssItem(c, client, c.Args[0], "")
	if err != nil {
		return nil, err
	}
	act := model.NewAction(action, item.Path)
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	form := url.Values{"itemPath": {item.Path}}
	for k, v := range extra {
		form[k] = v
	}
	if _, err := client.Post(c, endpoint, form); err != nil {
		return nil, err
	}
	return act, nil
}

// ruleCopy implements rename and clone, which share their shape.
func ruleCopy(c *Ctx, action, endpoint, fromParam, toParam, minVersion string) (any, error) {
	from, to := c.Args[0], c.Args[1]
	if strings.TrimSpace(to) == "" {
		return nil, c.invalid("the new rule name must not be empty")
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if minVersion != "" {
		if err := client.Require(c, minVersion, "`"+c.Spec.Path+"`"); err != nil {
			return nil, err
		}
	}
	rules, err := rssRules(c, client)
	if err != nil {
		return nil, err
	}
	if _, ok := rules[from]; !ok {
		return nil, ruleNotFound(from, rules)
	}
	if _, taken := rules[to]; taken {
		return nil, output.Errorf(output.CodeConflict, "an RSS rule named %q already exists", to).
			WithHint("Choose another name, or remove the existing rule first with `qbt-ai rss rule remove %s --yes`.", to)
	}
	act := model.NewAction(action, from).WithParams(map[string]any{"new_name": to})
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	if _, err := client.Post(c, endpoint, url.Values{fromParam: {from}, toParam: {to}}); err != nil {
		return nil, err
	}
	return act, nil
}

func runRuleSet(c *Ctx) (any, error) {
	name := c.Args[0]
	if strings.TrimSpace(name) == "" {
		return nil, c.invalid("the rule name must not be empty")
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	rules, err := rssRules(c, client)
	if err != nil {
		return nil, err
	}
	def, exists := rules[name]
	if !exists {
		def = map[string]any{"enabled": true}
	}
	changed := []string{}
	var changes []model.Change
	set := func(key, label string, v any) {
		var from any
		if exists {
			from = def[key]
		}
		changes = append(changes, model.Change{Key: label, From: from, To: v})
		def[key] = v
		changed = append(changed, label)
	}

	if file := c.String("from-json"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, output.Errorf(output.CodeNotFound, "cannot read %s: %v", file, err).WithHint("Pass the path of a JSON file on this machine.")
		}
		var given map[string]any
		if err := json.Unmarshal(data, &given); err != nil {
			return nil, c.invalid("%s is not a JSON rule definition: %v", file, err).
				WithHint("The file must hold one JSON object in qBittorrent's rule format, for example {\"mustContain\":\"Ubuntu\",\"affectedFeeds\":[\"https://example.org/feed.xml\"],\"enabled\":true}.")
		}
		def = given
		changed = append(changed, "definition")
	}
	for _, s := range []struct{ flag, key, label string }{
		{"must-contain", "mustContain", "must_contain"}, {"must-not-contain", "mustNotContain", "must_not_contain"},
		{"episode-filter", "episodeFilter", "episode_filter"}, {"category", "assignedCategory", "category"},
		{"save-path", "savePath", "save_path"},
	} {
		if c.Changed(s.flag) {
			set(s.key, s.label, c.String(s.flag))
		}
	}
	for _, b := range []struct{ flag, key, label string }{
		{"regex", "useRegex", "use_regex"}, {"smart-filter", "smartFilter", "smart_filter"},
		{"add-stopped", "addPaused", "add_stopped"}, {"enabled", "enabled", "enabled"},
	} {
		if c.Changed(b.flag) {
			set(b.key, b.label, c.String(b.flag) == "true")
		}
	}
	if c.Changed("ignore-days") {
		if c.Int("ignore-days") < 0 {
			return nil, c.invalid("--ignore-days must not be negative")
		}
		set("ignoreDays", "ignore_days", c.Int("ignore-days"))
	}
	// Newer servers keep per-torrent options in torrentParams and prefer
	// them over the legacy top-level keys; write both so every 5.x agrees.
	if c.Changed("category") || c.Changed("save-path") || c.Changed("tags") || c.Changed("add-stopped") {
		tp, _ := def["torrentParams"].(map[string]any)
		if tp == nil {
			tp = map[string]any{}
		}
		if c.Changed("category") {
			tp["category"] = c.String("category")
		}
		if c.Changed("save-path") {
			tp["save_path"] = c.String("save-path")
			if c.String("save-path") != "" {
				tp["use_auto_tmm"] = false
			}
		}
		if c.Changed("add-stopped") {
			tp["stopped"] = c.String("add-stopped") == "true"
		}
		if c.Changed("tags") {
			tags := c.Strings("tags")
			var from any
			if exists {
				from = tp["tags"]
			}
			changes = append(changes, model.Change{Key: "tags", From: from, To: tags})
			tp["tags"] = tags
			changed = append(changed, "tags")
		}
		def["torrentParams"] = tp
	}
	if c.Changed("feed") {
		items, err := rssItems(c, client, false)
		if err != nil {
			return nil, err
		}
		byPath, byURL := map[string]string{}, map[string]bool{}
		var paths []string
		for _, it := range items {
			if it.Type == "feed" && it.URL != nil {
				byPath[it.Path], byURL[*it.URL] = *it.URL, true
				paths = append(paths, it.Path)
			}
		}
		sort.Strings(paths)
		feeds := []string{}
		for _, f := range c.StringArray("feed") {
			switch {
			case byPath[f] != "":
				feeds = append(feeds, byPath[f])
			case byURL[f]:
				feeds = append(feeds, f)
			default:
				return nil, output.Errorf(output.CodeNotFound, "no feed has the path or URL %q", f).
					WithDetail("feeds", paths).
					WithHint("Existing feeds: %s. Subscribe first with `qbt-ai rss feed add URL --path NAME`.", listOrNone(paths))
			}
		}
		set("affectedFeeds", "affected_feeds", feeds)
	}
	if len(changed) == 0 {
		return nil, c.invalid("`rss rule set` needs at least one property flag").
			WithHint("For a new rule give at least --must-contain and --feed. Run `qbt-ai schema rss rule set` for all flags.")
	}
	if feeds, _ := def["affectedFeeds"].([]any); !exists && len(feeds) == 0 {
		if s, _ := def["affectedFeeds"].([]string); len(s) == 0 {
			return nil, c.invalid("a new rule needs at least one --feed, otherwise it can never match").
				WithHint("Add --feed with a feed path or URL from `qbt-ai rss list`.")
		}
	}

	raw, err := json.Marshal(def)
	if err != nil {
		return nil, output.Errorf(output.CodeInternal, "cannot encode the rule: %v", err)
	}
	act := model.NewAction("rss.rule.set", name).WithChanges(changes).WithParams(map[string]any{"created": !exists, "fields": changed})
	act.Items, act.Count = []string{name}, 1
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	if _, err := client.Post(c, "rss/setRule", url.Values{"ruleName": {name}, "ruleDef": {string(raw)}}); err != nil {
		return nil, err
	}
	return act, nil
}
