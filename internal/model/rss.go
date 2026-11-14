package model

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// RSSArticle is one article of a feed.
type RSSArticle struct {
	ID          string     `json:"id" desc:"Article id, used by rss mark-read --article."`
	Title       string     `json:"title"`
	PublishedAt *time.Time `json:"published_at" desc:"null when the feed gives no parseable date."`
	Link        *string    `json:"link"`
	TorrentURL  *string    `json:"torrent_url" desc:"What qBittorrent would download: a .torrent URL or a magnet link."`
	IsRead      bool       `json:"is_read"`
}

// RSSItem is a feed or a folder in the RSS tree.
type RSSItem struct {
	Path         string        `json:"path" desc:"Path in the RSS tree; folders are separated by a backslash. Every rss command addresses items by this path."`
	Type         string        `json:"type" enum:"feed,folder"`
	URL          *string       `json:"url" desc:"Feed URL; null for folders."`
	Title        *string       `json:"title" desc:"Title from the feed itself; null for folders and feeds not fetched yet."`
	HasError     *bool         `json:"has_error" desc:"True when the last fetch failed; see the log main command. null without --with-articles and for folders."`
	IsLoading    *bool         `json:"is_loading" desc:"null without --with-articles and for folders."`
	ArticleCount *int          `json:"article_count" desc:"null without --with-articles and for folders."`
	UnreadCount  *int          `json:"unread_count" desc:"null without --with-articles and for folders."`
	Articles     *[]RSSArticle `json:"articles" desc:"null without --with-articles and for folders."`
}

// RSSList is the output of `rss list`.
type RSSList struct {
	ProcessingEnabled      bool      `json:"processing_enabled" desc:"Whether qBittorrent fetches feeds at all (preference rss_processing_enabled)."`
	AutoDownloadingEnabled bool      `json:"auto_downloading_enabled" desc:"Whether rules download matching articles (preference rss_auto_downloading_enabled)."`
	Count                  int       `json:"count"`
	Items                  []RSSItem `json:"items"`
}

// RSSPathSeparator separates folders in an RSS item path.
const RSSPathSeparator = `\`

var articleDateLayouts = []string{"02 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 -0700", time.RFC1123Z, time.RFC1123, time.RFC3339}

func parseArticleDate(s string) *time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range articleDateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

// FlattenRSS turns the nested object of rss/items into a flat, sorted list.
// An object with a "url" key is a feed; any other object is a folder.
func FlattenRSS(tree map[string]json.RawMessage, withArticles bool) []RSSItem {
	var out []RSSItem
	var walk func(prefix string, node map[string]json.RawMessage)
	walk = func(prefix string, node map[string]json.RawMessage) {
		names := make([]string, 0, len(node))
		for n := range node {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, name := range names {
			path := name
			if prefix != "" {
				path = prefix + RSSPathSeparator + name
			}
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(node[name], &obj); err != nil {
				continue
			}
			if _, isFeed := obj["url"]; !isFeed {
				out = append(out, RSSItem{Path: path, Type: "folder"})
				walk(path, obj)
				continue
			}
			var feed struct {
				URL       string `json:"url"`
				Title     string `json:"title"`
				HasError  bool   `json:"hasError"`
				IsLoading bool   `json:"isLoading"`
				Articles  []struct {
					ID         string `json:"id"`
					Title      string `json:"title"`
					Date       string `json:"date"`
					Link       string `json:"link"`
					TorrentURL string `json:"torrentURL"`
					IsRead     bool   `json:"isRead"`
				} `json:"articles"`
			}
			_ = json.Unmarshal(node[name], &feed)
			item := RSSItem{Path: path, Type: "feed", URL: strPtr(feed.URL), Title: strPtr(feed.Title)}
			if withArticles {
				hasErr, loading := feed.HasError, feed.IsLoading
				item.HasError, item.IsLoading = &hasErr, &loading
				arts := make([]RSSArticle, 0, len(feed.Articles))
				unread := 0
				for _, a := range feed.Articles {
					if !a.IsRead {
						unread++
					}
					arts = append(arts, RSSArticle{
						ID: a.ID, Title: a.Title, PublishedAt: parseArticleDate(a.Date),
						Link: strPtr(a.Link), TorrentURL: strPtr(a.TorrentURL), IsRead: a.IsRead,
					})
				}
				n := len(arts)
				item.ArticleCount, item.UnreadCount, item.Articles = &n, &unread, &arts
			}
			out = append(out, item)
		}
	}
	walk("", tree)
	if out == nil {
		out = []RSSItem{}
	}
	return out
}

// RSSRule is one auto-download rule.
type RSSRule struct {
	Name                      string     `json:"name"`
	Enabled                   bool       `json:"enabled"`
	MustContain               string     `json:"must_contain" desc:"Article titles must match this. Words are ANDed, | separates alternatives, * and ? are wildcards; a regular expression when use_regex is true."`
	MustNotContain            string     `json:"must_not_contain"`
	UseRegex                  bool       `json:"use_regex"`
	EpisodeFilter             string     `json:"episode_filter" desc:"For example 1x01-; empty for none."`
	SmartFilter               bool       `json:"smart_filter" desc:"Skip episodes that were already downloaded."`
	AffectedFeeds             []string   `json:"affected_feeds" desc:"URLs of the feeds the rule applies to. A rule with no feeds never matches."`
	IgnoreDays                int        `json:"ignore_days" desc:"After a match, ignore further matches for this many days; 0 disables."`
	LastMatchAt               *time.Time `json:"last_match_at" desc:"Publication time of the last article the rule matched (not the time of the match); null if it never matched."`
	Category                  *string    `json:"category" desc:"Category for downloaded torrents; null for none."`
	SavePath                  *string    `json:"save_path" desc:"null means the default or the category's path."`
	AddStopped                *bool      `json:"add_stopped" desc:"null follows the global setting."`
	Tags                      []string   `json:"tags"`
	Priority                  int        `json:"priority"`
	PreviouslyMatchedEpisodes []string   `json:"previously_matched_episodes"`
}

// RSSRuleList is the output of `rss rule list`.
type RSSRuleList struct {
	AutoDownloadingEnabled bool      `json:"auto_downloading_enabled" desc:"Rules only download while this is true (preference rss_auto_downloading_enabled)."`
	Count                  int       `json:"count"`
	Rules                  []RSSRule `json:"rules"`
}

// RuleFromAPI converts one raw rule definition.
func RuleFromAPI(name string, def map[string]any) RSSRule {
	str := func(k string) string { s, _ := def[k].(string); return s }
	boolean := func(k string) bool { b, _ := def[k].(bool); return b }
	list := func(v any) []string {
		out := []string{}
		arr, _ := v.([]any)
		for _, x := range arr {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	r := RSSRule{
		Name: name, Enabled: boolean("enabled"), MustContain: str("mustContain"), MustNotContain: str("mustNotContain"),
		UseRegex: boolean("useRegex"), EpisodeFilter: str("episodeFilter"), SmartFilter: boolean("smartFilter"),
		AffectedFeeds: list(def["affectedFeeds"]), PreviouslyMatchedEpisodes: list(def["previouslyMatchedEpisodes"]),
		Tags: []string{},
	}
	if n, ok := def["ignoreDays"].(float64); ok {
		r.IgnoreDays = int(n)
	}
	if n, ok := def["priority"].(float64); ok {
		r.Priority = int(n)
	}
	r.LastMatchAt = parseArticleDate(str("lastMatch"))
	r.Category, r.SavePath = strPtr(str("assignedCategory")), strPtr(str("savePath"))
	if b, ok := def["addPaused"].(bool); ok {
		r.AddStopped = &b
	}
	if tp, ok := def["torrentParams"].(map[string]any); ok {
		r.Tags = list(tp["tags"])
		if r.Category == nil {
			c, _ := tp["category"].(string)
			r.Category = strPtr(c)
		}
		if r.SavePath == nil {
			p, _ := tp["save_path"].(string)
			r.SavePath = strPtr(p)
		}
		if b, ok := tp["stopped"].(bool); ok && r.AddStopped == nil {
			r.AddStopped = &b
		}
	}
	return r
}

// RSSFeedMatches is the articles of one feed that a rule matches.
type RSSFeedMatches struct {
	Feed     string   `json:"feed" desc:"Feed name."`
	Articles []string `json:"articles" desc:"Titles of the matching articles."`
}

// RSSRuleMatches is the output of `rss rule matches`.
type RSSRuleMatches struct {
	Rule  string           `json:"rule"`
	Count int              `json:"count" desc:"Total number of matching articles."`
	Feeds []RSSFeedMatches `json:"feeds"`
}
