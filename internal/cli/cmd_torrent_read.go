package cli

import (
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// defaultListLimit keeps an unqualified `torrent list` from flooding an
// agent's context on a large library. `total` always reports the real count.
const defaultListLimit = 50

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:    "torrent list",
			Summary: "List torrents with filtering, sorting, pagination, and field selection",
			Long: "With no selector, lists every torrent. Returns at most --limit torrents (default 50); `total` is the " +
				"number that match, so `offset + count < total` means there are more pages. Use --fields to keep the " +
				"output small: `--fields hash,name,state,progress` is enough for most decisions. Field names for --fields " +
				"and --sort are the property names of the Torrent definition.",
			Selectors: true,
			Endpoints: []string{"torrents/info", "torrents/categories", "torrents/tags"},
			Output:    model.TorrentList{},
			OutputNote: "With --fields, each element of `torrents` has only the requested properties of Torrent, in the " +
				"requested order.",
			Examples: []string{
				"qbt-ai torrent list --fields hash,name,state,progress",
				"qbt-ai torrent list --filter downloading --sort dl_speed --reverse --limit 10",
				"qbt-ai torrent list --category movies --sort added_at --reverse",
				"qbt-ai torrent list --filter errored --fields hash,name,state,tracker",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("sort", "added_at", "Field to sort by (any Torrent property except tags)")
				fs.Bool("reverse", false, "Sort in descending order")
				fs.Int("limit", defaultListLimit, "Maximum number of torrents to return; 0 means no limit")
				fs.Int("offset", 0, "Number of matching torrents to skip")
				fs.StringSlice("fields", nil, "Comma-separated Torrent properties to include (default: all)")
				fs.String("private", "", "Only private (true) or only public (false) torrents")
			},
			Enums:   map[string][]string{"private": {"true", "false"}},
			Columns: []string{"hash", "name", "state", "progress", "size", "dl_speed", "up_speed", "eta_seconds", "category"},
			Run:     runTorrentList,
		},
		{
			Path:      "torrent count",
			Summary:   "Count torrents, optionally only those matching selectors",
			Selectors: true,
			Endpoints: []string{"torrents/count", "torrents/info"},
			Output:    model.TorrentCount{},
			Examples:  []string{"qbt-ai torrent count", "qbt-ai torrent count --filter errored"},
			Run:       runTorrentCount,
		},
		{
			Path:    "torrent show",
			Summary: "Show full detail for the selected torrents, including their trackers",
			Long: "Everything `torrent list` reports plus average speeds, swarm totals, piece counts, and the tracker " +
				"list with each tracker's status and message. This is the command for diagnosing a torrent that is not " +
				"progressing. It makes two extra requests per torrent, so select narrowly.",
			Selectors: true,
			Endpoints: []string{"torrents/info", "torrents/properties", "torrents/trackers"},
			Output:    model.TorrentDetails{},
			Examples:  []string{"qbt-ai torrent show 8c2127", "qbt-ai torrent show --filter errored"},
			Columns:   []string{"hash", "name", "state", "progress", "num_seeds", "seeds_total", "peers_total", "availability"},
			Run:       runTorrentShow,
		},
	}
})

func runTorrentList(c *Ctx) (any, error) {
	limit, offset := c.Int("limit"), c.Int("offset")
	if limit < 0 {
		return nil, c.invalid("--limit must be 0 (no limit) or positive, got %d", limit)
	}
	if offset < 0 {
		return nil, c.invalid("--offset must not be negative, got %d", offset)
	}
	fields := c.Strings("fields")
	for _, f := range fields {
		if !contains(model.TorrentFields, f) {
			return nil, output.Errorf(output.CodeInvalidArgument, "unknown field %q in --fields", f).
				WithDetail("fields", model.TorrentFields).
				WithHint("Valid fields: %s.", strings.Join(model.TorrentFields, ", "))
		}
	}
	sortField := c.String("sort")
	sortKey, ok := model.SortKey(sortField)
	if !ok || sortField == "tags" {
		return nil, output.Errorf(output.CodeInvalidArgument, "cannot sort by %q", sortField).
			WithDetail("fields", model.TorrentFields).
			WithHint("Use a Torrent property such as name, added_at, size, progress, dl_speed, up_speed, ratio, eta_seconds, state.")
	}

	sel, err := c.resolve(false)
	if err != nil {
		return nil, err
	}
	list := sel.torrents
	if c.Changed("private") {
		want := c.String("private") == "true"
		kept := list[:0]
		for _, t := range list {
			if t.Private != nil && *t.Private == want {
				kept = append(kept, t)
			}
		}
		list = kept
	}
	sortTorrents(list, sortKey, c.Bool("reverse"))

	total := len(list)
	if offset > total {
		offset = total
	}
	page := list[offset:]
	var limitPtr *int
	if limit > 0 {
		limitPtr = &limit
		if len(page) > limit {
			page = page[:limit]
		}
	}

	if len(fields) == 0 {
		out := model.TorrentList{Total: total, Offset: offset, Limit: limitPtr, Count: len(page), Torrents: make([]model.Torrent, len(page))}
		for i, t := range page {
			out.Torrents[i] = model.FromAPI(t)
		}
		return out, nil
	}
	out := model.ProjectedTorrentList{Total: total, Offset: offset, Limit: limitPtr, Count: len(page), Torrents: make([]model.Ordered, len(page))}
	for i, t := range page {
		p, err := model.Project(model.FromAPI(t), fields)
		if err != nil {
			return nil, err
		}
		out.Torrents[i] = p
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func runTorrentCount(c *Ctx) (any, error) {
	hasSelector := len(c.Args) > 0 || c.String("filter") != "" || c.String("name") != "" || c.Changed("category") || c.Changed("tag")
	if !hasSelector {
		client, err := c.Client()
		if err != nil {
			return nil, err
		}
		n, err := client.TorrentCount(c)
		if err != nil {
			return nil, err
		}
		return model.TorrentCount{Count: n}, nil
	}
	sel, err := c.resolve(false)
	if err != nil {
		return nil, err
	}
	return model.TorrentCount{Count: len(sel.torrents)}, nil
}

func runTorrentShow(c *Ctx) (any, error) {
	sel, err := c.resolve(true)
	if err != nil {
		return nil, err
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	out := model.TorrentDetails{Count: len(sel.torrents), Torrents: make([]model.TorrentDetail, 0, len(sel.torrents))}
	for _, t := range sel.torrents {
		detail, err := torrentDetail(c, client, t)
		if err != nil {
			return nil, err
		}
		out.Torrents = append(out.Torrents, detail)
	}
	return out, nil
}

func torrentDetail(c *Ctx, client *qbt.Client, t qbt.Torrent) (model.TorrentDetail, error) {
	props, err := client.TorrentProperties(c, t.Hash)
	if err != nil {
		return model.TorrentDetail{}, err
	}
	trackers, err := client.TorrentTrackers(c, t.Hash)
	if err != nil {
		return model.TorrentDetail{}, err
	}
	return model.DetailFromAPI(t, props, trackers), nil
}
