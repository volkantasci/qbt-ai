package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// stateFilters are the values of --filter, as accepted by torrents/info.
var stateFilters = []string{
	"downloading", "seeding", "completed", "stopped", "running", "active",
	"inactive", "stalled", "stalled_uploading", "stalled_downloading",
	"checking", "moving", "errored",
}

func addSelectorFlags(fs *pflag.FlagSet) {
	fs.String("filter", "", "Select torrents by state group: "+strings.Join(stateFilters, ", "))
	fs.String("category", "", "Select torrents in this category (empty value: uncategorized)")
	fs.String("tag", "", "Select torrents with this tag (empty value: untagged)")
	fs.String("name", "", "Select torrents whose name contains this text, case-insensitive")
	fs.Bool("all", false, "Select every torrent")
}

// selection is the result of resolving the shared selectors.
type selection struct {
	torrents []qbt.Torrent
	// bulk is true when the targets were not named one by one, so a
	// mistaken selector could affect far more than intended.
	bulk bool
}

func (s *selection) hashes() []string {
	out := make([]string, len(s.torrents))
	for i, t := range s.torrents {
		out[i] = t.Hash
	}
	return out
}

const listHint = "Run `qbt-ai torrent list --fields hash,name,state` to see the torrents and their hashes."

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

// resolve turns the command line's selectors into torrents. With
// requireSelector, a command line that selects nothing is an error instead
// of meaning "everything".
func (c *Ctx) resolve(requireSelector bool) (*selection, error) {
	prefixes := make([]string, 0, len(c.Args))
	for _, a := range c.Args {
		p := strings.ToLower(strings.TrimSpace(a))
		if !isHex(p) || len(p) > 64 {
			return nil, output.Errorf(output.CodeInvalidArgument, "%q is not a torrent hash or hash prefix", a).
				WithHint("Hashes are hexadecimal. To select by name use --name TEXT. %s", listHint)
		}
		prefixes = append(prefixes, p)
	}
	all := c.Bool("all")
	filter := c.String("filter")
	name := c.String("name")
	hasCategory, hasTag := c.Changed("category"), c.Changed("tag")
	hasOther := filter != "" || name != "" || hasCategory || hasTag

	if all && (hasOther || len(prefixes) > 0) {
		return nil, output.Errorf(output.CodeInvalidArgument, "--all cannot be combined with hashes or other selectors").
			WithHint("Use --all alone, or drop it and keep the narrower selectors.")
	}
	if !all && !hasOther && len(prefixes) == 0 && requireSelector {
		return nil, output.Errorf(output.CodeInvalidArgument, "`%s` needs to know which torrents to act on", c.Spec.Path).
			WithHint("Pass one or more hashes, or --filter, --category, --tag, --name, or --all. %s", listHint)
	}
	if filter != "" {
		if err := c.oneOf("filter", filter, stateFilters); err != nil {
			return nil, err
		}
	}

	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	opts := qbt.ListOptions{Filter: filter}
	if hasCategory {
		cat := c.String("category")
		if cat != "" {
			cats, err := client.Categories(c)
			if err != nil {
				return nil, err
			}
			if _, ok := cats[cat]; !ok {
				names := make([]string, 0, len(cats))
				for n := range cats {
					names = append(names, n)
				}
				sort.Strings(names)
				return nil, output.Errorf(output.CodeNotFound, "category %q does not exist", cat).
					WithDetail("categories", names).
					WithHint("Existing categories: %s. Category names are case-sensitive.", listOrNone(names))
			}
		}
		opts.Category = &cat
	}
	if hasTag {
		tag := c.String("tag")
		if tag != "" {
			tags, err := client.Tags(c)
			if err != nil {
				return nil, err
			}
			found := false
			for _, t := range tags {
				if t == tag {
					found = true
				}
			}
			if !found {
				sort.Strings(tags)
				return nil, output.Errorf(output.CodeNotFound, "tag %q does not exist", tag).
					WithDetail("tags", tags).
					WithHint("Existing tags: %s. Tag names are case-sensitive.", listOrNone(tags))
			}
		}
		opts.Tag = &tag
	}

	list, err := client.Torrents(c, opts)
	if err != nil {
		return nil, err
	}
	if name != "" {
		needle := strings.ToLower(name)
		kept := list[:0]
		for _, t := range list {
			if strings.Contains(strings.ToLower(t.Name), needle) {
				kept = append(kept, t)
			}
		}
		list = kept
	}
	if len(prefixes) == 0 {
		return &selection{torrents: list, bulk: true}, nil
	}

	var picked []qbt.Torrent
	seen := map[string]bool{}
	for _, p := range prefixes {
		var matches []qbt.Torrent
		for _, t := range list {
			if strings.HasPrefix(t.Hash, p) || strings.HasPrefix(t.InfohashV1, p) || strings.HasPrefix(t.InfohashV2, p) {
				matches = append(matches, t)
			}
		}
		switch len(matches) {
		case 0:
			msg := fmt.Sprintf("no torrent matches hash %q", p)
			if hasOther {
				msg += " among the torrents selected by the other selectors"
			}
			return nil, output.Errorf(output.CodeNotFound, "%s", msg).
				WithDetail("selector", p).WithHint("%s", listHint)
		case 1:
			if !seen[matches[0].Hash] {
				seen[matches[0].Hash] = true
				picked = append(picked, matches[0])
			}
		default:
			cands := make([]map[string]string, 0, len(matches))
			for _, m := range matches {
				cands = append(cands, map[string]string{"hash": m.Hash, "name": m.Name})
			}
			return nil, output.Errorf(output.CodeAmbiguousSelector, "hash prefix %q matches %d torrents", p, len(matches)).
				WithDetail("selector", p).WithDetail("candidates", cands).
				WithHint("Use a longer prefix or the full hash of one of details.candidates.")
		}
	}
	return &selection{torrents: picked, bulk: false}, nil
}

// resolveOne resolves a single hash argument to exactly one torrent.
func (c *Ctx) resolveOne(arg string) (qbt.Torrent, error) {
	saved := c.Args
	c.Args = []string{arg}
	defer func() { c.Args = saved }()
	sel, err := c.resolve(true)
	if err != nil {
		return qbt.Torrent{}, err
	}
	return sel.torrents[0], nil
}

func listOrNone(items []string) string {
	if len(items) == 0 {
		return "(none)"
	}
	return strings.Join(items, ", ")
}
