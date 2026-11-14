package cli

import (
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:      "category list",
			Summary:   "List categories with their save paths and how many torrents each holds",
			Endpoints: []string{"torrents/categories", "torrents/info"},
			Output:    model.CategoryList{},
			Examples:  []string{"qbt-ai category list"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				cats, err := client.Categories(c)
				if err != nil {
					return nil, err
				}
				torrents, err := client.Torrents(c, qbt.ListOptions{})
				if err != nil {
					return nil, err
				}
				counts := map[string]int{}
				for _, t := range torrents {
					counts[t.Category]++
				}
				out := model.CategoryList{Categories: []model.Category{}}
				for _, name := range sortedKeys(cats) {
					cat := cats[name]
					m := model.Category{Name: name, SavePath: strOrNil(cat.SavePath), DownloadPathMode: "default", TorrentCount: counts[name]}
					switch dp := cat.DownloadPath.(type) {
					case string:
						if dp != "" {
							m.DownloadPath, m.DownloadPathMode = &dp, "custom"
						}
					case bool:
						if !dp {
							m.DownloadPathMode = "disabled"
						}
					}
					out.Categories = append(out.Categories, m)
				}
				out.Count = len(out.Categories)
				return out, nil
			},
		},
		{
			Path:    "category create",
			Summary: "Create a category",
			Long: "With --save-path, torrents in the category that use automatic torrent management are stored there. " +
				"Use / in the name for a subcategory (for example movies/4k); the server must have subcategories enabled.",
			Args:      []Arg{{Name: "name", Required: true, Desc: "Category name"}},
			Mutating:  true,
			Endpoints: []string{"torrents/categories", "torrents/createCategory"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai category create movies --save-path /downloads/movies"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("save-path", "", "Directory on the server for this category")
				fs.String("download-path", "", "Directory on the server for incomplete data of this category")
			},
			Run: func(c *Ctx) (any, error) {
				name := c.Args[0]
				if strings.TrimSpace(name) == "" {
					return nil, c.invalid("the category name must not be empty")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				cats, err := client.Categories(c)
				if err != nil {
					return nil, err
				}
				if _, exists := cats[name]; exists {
					return nil, output.Errorf(output.CodeConflict, "category %q already exists", name).
						WithHint("Use it as it is, or change it with `qbt-ai category edit %s`. See `qbt-ai category list`.", name)
				}
				form := url.Values{"category": {name}, "savePath": {c.String("save-path")}}
				params := map[string]any{}
				if c.Changed("save-path") {
					params["save_path"] = c.String("save-path")
				}
				if c.Changed("download-path") {
					form.Set("downloadPathEnabled", "true")
					form.Set("downloadPath", c.String("download-path"))
					params["download_path"] = c.String("download-path")
				}
				act := model.NewAction("category.create", name).WithParams(params)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/createCategory", form); err != nil {
					e := output.AsError(err)
					if e.Code == output.CodeConflict {
						e.Message = "qBittorrent rejected the category name " + quote(name)
						return nil, e.WithHint(`Category names must not contain \ or start or end with /, and // is not allowed. A name with / needs subcategories enabled (` + "`qbt-ai app prefs get use_subcategories`).")
					}
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:    "category edit",
			Summary: "Change the save path or download path of a category",
			Long: "Torrents in the category that use automatic torrent management are moved to the new save path. " +
				"--download-path sets a directory for incomplete data; --download-path-mode default or disabled removes it.",
			Args:      []Arg{{Name: "name", Required: true, Desc: "Category name"}},
			Mutating:  true,
			Endpoints: []string{"torrents/categories", "torrents/editCategory"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai category edit movies --save-path /mnt/big/movies"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("save-path", "", "New directory on the server for this category")
				fs.String("download-path", "", "Directory for incomplete data (implies --download-path-mode custom)")
				fs.String("download-path-mode", "", "default follows the global setting, disabled turns it off for the category")
			},
			Enums: map[string][]string{"download-path-mode": {"default", "custom", "disabled"}},
			Run: func(c *Ctx) (any, error) {
				name := c.Args[0]
				if !c.Changed("save-path") && !c.Changed("download-path") && !c.Changed("download-path-mode") {
					return nil, c.invalid("`category edit` needs --save-path, --download-path, or --download-path-mode")
				}
				mode := c.String("download-path-mode")
				if c.Changed("download-path") {
					if mode != "" && mode != "custom" {
						return nil, c.invalid("--download-path cannot be combined with --download-path-mode %s", mode)
					}
					mode = "custom"
				} else if mode == "custom" {
					return nil, c.invalid("--download-path-mode custom needs --download-path PATH")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				cats, err := client.Categories(c)
				if err != nil {
					return nil, err
				}
				cur, ok := cats[name]
				if !ok {
					return nil, categoryNotFound(name, cats)
				}
				// Older servers require savePath on every edit, so always
				// send it: the new value, or the current one.
				save := cur.SavePath
				var changes []model.Change
				if c.Changed("save-path") {
					save = c.String("save-path")
					changes = append(changes, model.Change{Key: "save_path", From: strOrNil(cur.SavePath), To: save})
				}
				form := url.Values{"category": {name}, "savePath": {save}}
				switch mode {
				case "custom":
					form.Set("downloadPathEnabled", "true")
					form.Set("downloadPath", c.String("download-path"))
					changes = append(changes, model.Change{Key: "download_path", From: cur.DownloadPath, To: c.String("download-path")})
				case "disabled":
					form.Set("downloadPathEnabled", "false")
					changes = append(changes, model.Change{Key: "download_path_mode", From: nil, To: "disabled"})
				case "default":
					form.Set("downloadPathEnabled", "")
					changes = append(changes, model.Change{Key: "download_path_mode", From: nil, To: "default"})
				}
				act := model.NewAction("category.edit", name).WithChanges(changes)
				act.Items, act.Count = []string{name}, 1
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/editCategory", form); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:    "category remove",
			Summary: "Delete categories",
			Long: "The torrents in a removed category are kept and become uncategorized; no data is deleted. " +
				"The confirmation lists how many torrents each category holds.",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Category name"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"torrents/categories", "torrents/info", "torrents/removeCategories"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai category remove old-stuff --dry-run", "qbt-ai category remove old-stuff --yes"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				cats, err := client.Categories(c)
				if err != nil {
					return nil, err
				}
				for _, name := range c.Args {
					if _, ok := cats[name]; !ok {
						return nil, categoryNotFound(name, cats)
					}
				}
				torrents, err := client.Torrents(c, qbt.ListOptions{})
				if err != nil {
					return nil, err
				}
				affected := map[string]any{}
				total := 0
				for _, name := range c.Args {
					n := 0
					for _, t := range torrents {
						if t.Category == name {
							n++
						}
					}
					affected[name] = n
					total += n
				}
				act := model.NewAction("category.remove", c.Args...).
					WithParams(map[string]any{"torrents_per_category": affected, "torrents_uncategorized": total}).
					WithMessage("category remove would delete %d categor(ies); %d torrent(s) would become uncategorized (no torrent or data is deleted)", len(c.Args), total)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/removeCategories", url.Values{"categories": {strings.Join(c.Args, "\n")}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "tag list",
			Summary:   "List tags and how many torrents carry each",
			Endpoints: []string{"torrents/tags", "torrents/info"},
			Output:    model.TagList{},
			Examples:  []string{"qbt-ai tag list"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				tags, counts, err := tagUsage(c, client)
				if err != nil {
					return nil, err
				}
				out := model.TagList{Count: len(tags), Tags: make([]model.TagInfo, len(tags))}
				for i, t := range tags {
					out.Tags[i] = model.TagInfo{Name: t, TorrentCount: counts[t]}
				}
				return out, nil
			},
		},
		{
			Path:      "tag create",
			Summary:   "Create tags",
			Long:      "Creating a tag that already exists is harmless. To tag torrents use `torrent tag add`, which also creates missing tags.",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Tag name (no commas)"}},
			Mutating:  true,
			Endpoints: []string{"torrents/createTags"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai tag create keep archive"},
			Run: func(c *Ctx) (any, error) {
				for _, t := range c.Args {
					if strings.Contains(t, ",") || strings.TrimSpace(t) == "" {
						return nil, c.invalid("tag %q is not valid: tags must be non-empty and contain no comma", t)
					}
				}
				act := model.NewAction("tag.create", c.Args...)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "torrents/createTags", url.Values{"tags": {strings.Join(c.Args, ",")}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "tag delete",
			Summary:   "Delete tags everywhere",
			Long:      "Removes the tags from the tag list and from every torrent that carries them. Torrents and data are not touched. To take a tag off some torrents only, use `torrent tag remove`.",
			Args:      []Arg{{Name: "name", Required: true, Repeatable: true, Desc: "Tag name"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"torrents/tags", "torrents/info", "torrents/deleteTags"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai tag delete temp --dry-run", "qbt-ai tag delete temp --yes"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				tags, counts, err := tagUsage(c, client)
				if err != nil {
					return nil, err
				}
				affected := map[string]any{}
				total := 0
				for _, name := range c.Args {
					if !contains(tags, name) {
						return nil, output.Errorf(output.CodeNotFound, "tag %q does not exist", name).
							WithDetail("tags", tags).
							WithHint("Existing tags: %s. Tag names are case-sensitive.", listOrNone(tags))
					}
					affected[name] = counts[name]
					total += counts[name]
				}
				act := model.NewAction("tag.delete", c.Args...).
					WithParams(map[string]any{"torrents_per_tag": affected}).
					WithMessage("tag delete would delete %d tag(s) and take them off %d torrent(s)", len(c.Args), total)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/deleteTags", url.Values{"tags": {strings.Join(c.Args, ",")}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
	}
})

func quote(s string) string { return `"` + s + `"` }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func categoryNotFound(name string, cats map[string]qbt.Category) error {
	names := sortedKeys(cats)
	return output.Errorf(output.CodeNotFound, "category %q does not exist", name).
		WithDetail("categories", names).
		WithHint("Existing categories: %s. Category names are case-sensitive.", listOrNone(names))
}

// tagUsage returns the sorted tag list and the number of torrents per tag.
func tagUsage(c *Ctx, client *qbt.Client) ([]string, map[string]int, error) {
	tags, err := client.Tags(c)
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(tags)
	torrents, err := client.Torrents(c, qbt.ListOptions{})
	if err != nil {
		return nil, nil, err
	}
	counts := map[string]int{}
	for _, t := range torrents {
		for _, tag := range model.SplitTags(t.Tags) {
			counts[tag]++
		}
	}
	return tags, counts, nil
}
