package cli

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

var boolValues = []string{"true", "false"}

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:    "torrent set",
			Summary: "Change properties of torrents: category, limits, share limits, flags, paths, comment",
			Long: "Give at least one property flag; every flag given is applied to all selected torrents. Boolean " +
				"properties take an explicit true or false, so the command is safe to repeat. Speed limits are bytes per " +
				"second or `unlimited`. Share limits (--ratio-limit, --seeding-time-limit, --inactive-seeding-time-limit) " +
				"take a value, `global` (follow the global setting), or `unlimited`; the ones you do not mention keep their " +
				"current value. --set-category assigns a category (--category is the selector, as everywhere) and " +
				"--set-category \"\" removes it. --save-path and --download-path have no effect on " +
				"torrents with automatic torrent management on; use `torrent move` or --auto-tmm false first.",
			Selectors: true,
			Mutating:  true,
			Confirm:   ConfirmBulk,
			Endpoints: []string{
				"torrents/info", "torrents/categories", "torrents/setCategory", "torrents/setAutoManagement",
				"torrents/setForceStart", "torrents/setSuperSeeding", "torrents/toggleSequentialDownload",
				"torrents/toggleFirstLastPiecePrio", "torrents/setUploadLimit", "torrents/setDownloadLimit",
				"torrents/setShareLimits", "torrents/setComment", "torrents/setSavePath", "torrents/setDownloadPath",
			},
			Output: model.TorrentAction{},
			Examples: []string{
				"qbt-ai torrent set 8c2127 --set-category linux",
				"qbt-ai torrent set 8c2127 --dl-limit 1048576 --up-limit unlimited",
				"qbt-ai torrent set --category movies --ratio-limit 2.0 --share-limit-action stop --yes",
				"qbt-ai torrent set 8c2127 --sequential true --first-last-piece true",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("set-category", "", "Assign this category; an empty value removes the category")
				fs.String("auto-tmm", "", "Automatic torrent management: true or false")
				fs.String("force-start", "", "Ignore queue limits: true or false")
				fs.String("super-seeding", "", "Super seeding mode: true or false")
				fs.String("sequential", "", "Download pieces in order: true or false")
				fs.String("first-last-piece", "", "Prioritize first and last pieces: true or false")
				fs.String("up-limit", "", "Upload limit in bytes per second, or `unlimited`")
				fs.String("dl-limit", "", "Download limit in bytes per second, or `unlimited`")
				fs.String("ratio-limit", "", "Ratio limit: a number, `global`, or `unlimited`")
				fs.String("seeding-time-limit", "", "Seeding time limit in seconds, `global`, or `unlimited`")
				fs.String("inactive-seeding-time-limit", "", "Inactive seeding time limit in seconds, `global`, or `unlimited`")
				fs.String("share-limit-action", "", "What to do when a share limit is reached (qBittorrent 5.2+)")
				fs.String("comment", "", "Torrent comment (qBittorrent 5.2+)")
				fs.String("save-path", "", "Save path for torrents without automatic management")
				fs.String("download-path", "", "Path for incomplete data; an empty value disables it")
			},
			Enums: map[string][]string{
				"auto-tmm": boolValues, "force-start": boolValues, "super-seeding": boolValues,
				"sequential": boolValues, "first-last-piece": boolValues,
				"share-limit-action": shareLimitActions,
			},
			Run: runTorrentSet,
		},
		tagSpec("add", "Add tags to torrents", "Tags that do not exist yet are created.", "torrent.tag.add"),
		tagSpec("remove", "Remove tags from torrents", "The tags stay in the tag list; use `tag delete` to remove them everywhere.", "torrent.tag.remove"),
		tagSpec("set", "Replace the tags of torrents with exactly the given set", "An empty --tags value removes every tag from the selected torrents.", "torrent.tag.set"),
	}
})

// The category selector and the category to assign would collide on one
// flag name, so `torrent set` assigns with --set-category.

func tagSpec(verb, summary, long, action string) *Spec {
	return &Spec{
		Path:      "torrent tag " + verb,
		Summary:   summary,
		Long:      long + " The --tag selector (singular) picks torrents; --tags (plural) is the list to apply.",
		Selectors: true,
		Mutating:  true,
		Confirm:   ConfirmBulk,
		Endpoints: []string{"torrents/info", "torrents/addTags", "torrents/removeTags", "torrents/setTags"},
		Output:    model.TorrentAction{},
		Examples:  []string{"qbt-ai torrent tag " + verb + " 8c2127 --tags keep,archive"},
		Flags: func(fs *pflag.FlagSet) {
			fs.StringSlice("tags", nil, "Comma-separated tags (required)")
		},
		Run: func(c *Ctx) (any, error) { return runTorrentTag(c, verb, action) },
	}
}

func runTorrentTag(c *Ctx, verb, action string) (any, error) {
	tags := c.Strings("tags")
	if !c.Changed("tags") || (len(tags) == 0 && verb != "set") {
		return nil, c.invalid("`torrent tag %s` needs --tags", verb).
			WithHint("Pass --tags with a comma-separated list, for example --tags keep,archive. Note --tag (singular) is the selector, --tags is the list to apply.")
	}
	for _, t := range tags {
		if strings.Contains(t, ",") {
			return nil, c.invalid("tag %q contains a comma, which qBittorrent does not allow", t)
		}
	}
	sel, err := c.resolve(true)
	if err != nil {
		return nil, err
	}
	act := model.NewTorrentAction(action, model.Targets(sel.torrents), map[string]any{"tags": tags}).
		WithMessage("`%s` would change the tags of %d torrent(s)", c.Spec.Path, len(sel.torrents))
	if doc, err, stop := c.gate(act, sel.bulk); stop {
		return doc, err
	}
	if act.Count == 0 {
		return act, nil
	}
	client, _ := c.Client()
	joined := url.Values{"tags": {strings.Join(tags, ",")}}
	switch verb {
	case "add":
		err = client.TorrentsPost(c, "addTags", act.Hashes, joined)
	case "remove":
		err = client.TorrentsPost(c, "removeTags", act.Hashes, joined)
	case "set":
		var ver qbt.Version
		if ver, err = client.ServerVersion(c); err != nil {
			return nil, err
		}
		if ver.AtLeast(qbt.MustVersion("5.1.0")) {
			err = client.TorrentsPost(c, "setTags", act.Hashes, joined)
			break
		}
		// 5.0 has no setTags: clear, then add. An empty `tags` parameter
		// makes removeTags remove every tag.
		if err = client.TorrentsPost(c, "removeTags", act.Hashes, url.Values{"tags": {""}}); err == nil && len(tags) > 0 {
			err = client.TorrentsPost(c, "addTags", act.Hashes, joined)
		}
	}
	if err != nil {
		return nil, err
	}
	return act, nil
}

func runTorrentSet(c *Ctx) (any, error) {
	type step struct {
		key  string
		desc any
		run  func(client *qbt.Client, sel []qbt.Torrent) error
	}
	var steps []step
	hashesOf := func(ts []qbt.Torrent) []string {
		out := make([]string, len(ts))
		for i, t := range ts {
			out[i] = t.Hash
		}
		return out
	}
	post := func(endpoint string, form url.Values) func(*qbt.Client, []qbt.Torrent) error {
		return func(client *qbt.Client, sel []qbt.Torrent) error {
			return client.TorrentsPost(c, endpoint, hashesOf(sel), form)
		}
	}

	if c.Changed("set-category") {
		cat := c.String("set-category")
		steps = append(steps, step{"category", cat, func(client *qbt.Client, sel []qbt.Torrent) error {
			err := client.TorrentsPost(c, "setCategory", hashesOf(sel), url.Values{"category": {cat}})
			if e := output.AsError(err); e != nil && e.Code == output.CodeConflict {
				return categoryMissing(c, client, cat)
			}
			return err
		}})
	}
	for _, b := range []struct{ flag, key, endpoint, param string }{
		{"auto-tmm", "auto_tmm", "setAutoManagement", "enable"},
		{"force-start", "force_start", "setForceStart", "value"},
		{"super-seeding", "super_seeding", "setSuperSeeding", "value"},
	} {
		if c.Changed(b.flag) {
			v := c.String(b.flag)
			steps = append(steps, step{b.key, v == "true", post(b.endpoint, url.Values{b.param: {v}})})
		}
	}
	// The API only offers toggles for these two. Toggle exactly the torrents
	// whose current value differs, so the command is idempotent.
	for _, tg := range []struct {
		flag, key, endpoint string
		current             func(qbt.Torrent) bool
	}{
		{"sequential", "sequential", "toggleSequentialDownload", func(t qbt.Torrent) bool { return t.SeqDL }},
		{"first-last-piece", "first_last_piece", "toggleFirstLastPiecePrio", func(t qbt.Torrent) bool { return t.FLPiecePrio }},
	} {
		if c.Changed(tg.flag) {
			want := c.String(tg.flag) == "true"
			tg := tg
			steps = append(steps, step{tg.key, want, func(client *qbt.Client, sel []qbt.Torrent) error {
				var differ []string
				for _, t := range sel {
					if tg.current(t) != want {
						differ = append(differ, t.Hash)
					}
				}
				if len(differ) == 0 {
					return nil
				}
				return client.TorrentsPost(c, tg.endpoint, differ, nil)
			}})
		}
	}
	for _, lim := range []struct{ flag, key, endpoint string }{
		{"up-limit", "up_limit", "setUploadLimit"},
		{"dl-limit", "dl_limit", "setDownloadLimit"},
	} {
		if c.Changed(lim.flag) {
			n, err := parseSpeedLimit(lim.flag, c.String(lim.flag))
			if err != nil {
				return nil, err
			}
			steps = append(steps, step{lim.key, positive(n), post(lim.endpoint, url.Values{"limit": {strconv.FormatInt(n, 10)}})})
		}
	}

	// Share limits travel together in one request, so unspecified ones are
	// filled in per torrent from its current values.
	type shareChange struct {
		ratio            *float64
		seeding, inactiv *int64
		action           *string
	}
	var share shareChange
	shareDesc := map[string]any{}
	if c.Changed("ratio-limit") {
		v, err := parseRatioLimit("ratio-limit", c.String("ratio-limit"))
		if err != nil {
			return nil, err
		}
		share.ratio = &v
		shareDesc["ratio_limit"] = c.String("ratio-limit")
	}
	if c.Changed("seeding-time-limit") {
		v, err := parseTimeLimit("seeding-time-limit", c.String("seeding-time-limit"))
		if err != nil {
			return nil, err
		}
		share.seeding = &v
		shareDesc["seeding_time_limit"] = c.String("seeding-time-limit")
	}
	if c.Changed("inactive-seeding-time-limit") {
		v, err := parseTimeLimit("inactive-seeding-time-limit", c.String("inactive-seeding-time-limit"))
		if err != nil {
			return nil, err
		}
		share.inactiv = &v
		shareDesc["inactive_seeding_time_limit"] = c.String("inactive-seeding-time-limit")
	}
	if c.Changed("share-limit-action") {
		v := shareLimitActionAPI(c.String("share-limit-action"))
		share.action = &v
		shareDesc["share_limit_action"] = c.String("share-limit-action")
	}
	if len(shareDesc) > 0 {
		steps = append(steps, step{"share_limits", shareDesc, func(client *qbt.Client, sel []qbt.Torrent) error {
			if share.action != nil {
				// Older servers accept the parameter and ignore it.
				if err := client.Require(c, "5.2.0", "`torrent set --share-limit-action`"); err != nil {
					return err
				}
			}
			// Group torrents that end up with identical parameters.
			groups := map[string][]string{}
			forms := map[string]url.Values{}
			for _, t := range sel {
				ratio, seeding, inactive := t.RatioLimit, t.SeedingTimeLimit, t.InactiveSeedingTimeLimit
				action, mode := "Default", "Default"
				if t.ShareLimitAction != nil {
					action = *t.ShareLimitAction
				}
				if t.ShareLimitsMode != nil {
					mode = *t.ShareLimitsMode
				}
				if share.ratio != nil {
					ratio = *share.ratio
				}
				if share.seeding != nil {
					seeding = *share.seeding
				}
				if share.inactiv != nil {
					inactive = *share.inactiv
				}
				if share.action != nil {
					action = *share.action
				}
				form := url.Values{
					"ratioLimit":               {formatFloat(ratio)},
					"seedingTimeLimit":         {strconv.FormatInt(seeding, 10)},
					"inactiveSeedingTimeLimit": {strconv.FormatInt(inactive, 10)},
					"shareLimitAction":         {action},
					"shareLimitsMode":          {mode},
				}
				key := form.Encode()
				groups[key] = append(groups[key], t.Hash)
				forms[key] = form
			}
			keys := make([]string, 0, len(groups))
			for k := range groups {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if err := client.TorrentsPost(c, "setShareLimits", groups[k], forms[k]); err != nil {
					return err
				}
			}
			return nil
		}})
	}
	if c.Changed("comment") {
		comment := c.String("comment")
		steps = append(steps, step{"comment", comment, func(client *qbt.Client, sel []qbt.Torrent) error {
			if err := client.Require(c, "5.2.0", "`torrent set --comment`"); err != nil {
				return err
			}
			return client.TorrentsPost(c, "setComment", hashesOf(sel), url.Values{"comment": {comment}})
		}})
	}
	for _, pth := range []struct{ flag, key, endpoint string }{
		{"save-path", "save_path", "setSavePath"},
		{"download-path", "download_path", "setDownloadPath"},
	} {
		if c.Changed(pth.flag) {
			path := c.String(pth.flag)
			if path == "" && pth.flag == "save-path" {
				return nil, c.invalid("--save-path must not be empty")
			}
			pth := pth
			steps = append(steps, step{pth.key, path, func(client *qbt.Client, sel []qbt.Torrent) error {
				// These two endpoints name the hashes "id".
				_, err := client.Post(c, "torrents/"+pth.endpoint, url.Values{"id": {qbt.HashesParam(hashesOf(sel))}, "path": {path}})
				return pathError(err, path)
			}})
		}
	}

	if len(steps) == 0 {
		return nil, c.invalid("`torrent set` needs at least one property to change").
			WithHint("Add a property flag such as --set-category, --dl-limit, --up-limit, --ratio-limit, --auto-tmm, --force-start, --sequential, --comment. Run `qbt-ai schema torrent set` for the full list.")
	}

	sel, err := c.resolve(true)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	for _, s := range steps {
		params[s.key] = s.desc
	}
	act := model.NewTorrentAction("torrent.set", model.Targets(sel.torrents), params).
		WithMessage("`torrent set` would change %d propert(ies) of %d torrent(s)", len(steps), len(sel.torrents))
	if doc, err, stop := c.gate(act, sel.bulk); stop {
		return doc, err
	}
	if act.Count == 0 {
		return act, nil
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	for _, s := range steps {
		if err := s.run(client, sel.torrents); err != nil {
			e := output.AsError(err)
			return nil, e.WithDetail("failed_property", s.key)
		}
	}
	return act, nil
}

// categoryMissing explains a setCategory conflict: the category is unknown.
func categoryMissing(c *Ctx, client *qbt.Client, cat string) error {
	cats, err := client.Categories(c)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cats))
	for n := range cats {
		names = append(names, n)
	}
	sort.Strings(names)
	return output.Errorf(output.CodeNotFound, "category %q does not exist", cat).
		WithDetail("categories", names).
		WithHint("Existing categories: %s. Create it first with `qbt-ai category create %s`.", listOrNone(names), cat)
}
