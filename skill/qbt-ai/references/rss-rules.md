# RSS auto-download rules

A rule tells qBittorrent which articles of which feeds to download. Create and
change rules with `qbt-ai rss rule set <name> ...`; run
`qbt-ai schema rss rule set` for the flags.

## What has to be true for a rule to download anything

1. The preference `rss_processing_enabled` is true (feeds are fetched).
2. The preference `rss_auto_downloading_enabled` is true (rules are applied).
3. The rule is enabled and has at least one feed (`--feed`, by path or URL).
4. An article's title matches `--must-contain`, does not match
   `--must-not-contain`, and passes the episode filter if there is one.

`qbt-ai rss list` reports the first two as `processing_enabled` and
`auto_downloading_enabled`. `qbt-ai rss rule matches <name>` shows which of the
articles already fetched a rule catches, also for a disabled rule.

To test a pattern without downloading anything, save the rule with
`--enabled false`, run `rss rule matches`, adjust, and enable it with
`rss rule set <name> --enabled true` once the matches are right. An enabled
rule downloads its matches immediately.

Rules are applied to unread articles, both existing ones when a rule is saved
and new ones as they arrive. An article is marked read once a rule has
downloaded it, so it is not downloaded twice; an article marked read by hand
(`rss mark-read`) is skipped by rules from then on.

## Pattern syntax (`--must-contain`, `--must-not-contain`)

Without `--regex true`, a pattern is a wildcard expression, matched against the
article title without regard to case:

| Syntax | Meaning | Example |
|---|---|---|
| words separated by spaces | every word must appear, in any order | `ubuntu amd64` matches "Ubuntu 26.04 Desktop amd64" |
| `*` | any run of characters; keeps the parts in order | `ubuntu*amd64` |
| `?` | exactly one character | `S0?E01` |
| `\|` | separates alternatives; one of them must match | `1080p\|2160p` |

Each word is matched anywhere in the title, so `web` also matches "WEBRip".
For `--must-not-contain`, the article is rejected when any alternative matches.

An alternative applies to the whole expression: `ubuntu desktop|server` means
"`ubuntu` and `desktop`" or "`server`", not "`ubuntu` and one of the two". Write
`ubuntu desktop|ubuntu server`.

With `--regex true` both patterns are regular expressions (Perl-compatible),
still matched without regard to case, for example
`^My\.Show\.S\d+E\d+.*1080p`.

## Episode filter (`--episode-filter`)

Format: `<season>x<episodes>;` where episodes are separated by `;` and the
filter ends with `;`.

| Filter | Matches |
|---|---|
| `1x05;` | season 1, episode 5 |
| `1x05;08;` | season 1, episodes 5 and 8 |
| `1x05-10;` | season 1, episodes 5 through 10 |
| `2x01-;` | season 2 from episode 1 on, and every later season |

Titles are recognized in the forms `S01E05` and `1x05`.

`--smart-filter true` makes qBittorrent remember which episodes a rule has
downloaded and skip repeats, except releases marked PROPER or REPACK.

## What happens to matched torrents

| Flag | Effect |
|---|---|
| `--category NAME` | Assign the category. A category that does not exist is created without a save path |
| `--save-path PATH` | Save to this server path. Use it whenever the location matters: a category's own save path is applied only when the server adds torrents with automatic management (preference `auto_tmm_enabled`) |
| `--tags a,b` | Assign tags |
| `--add-stopped true` | Add without starting, for review |
| `--ignore-days N` | After a match, ignore further matches for N days |

## A complete example

```
qbt-ai app prefs set rss_processing_enabled=true rss_auto_downloading_enabled=true --yes
qbt-ai category create tv --save-path /downloads/tv
qbt-ai rss feed add https://example.org/rss --path Shows
qbt-ai rss list --with-articles
qbt-ai rss rule set my-show \
    --must-contain "My Show*1080p" --must-not-contain "CAM|TS" \
    --episode-filter "3x01-;" --smart-filter true \
    --feed Shows --category tv --save-path /downloads/tv --enabled false
qbt-ai rss rule matches my-show
qbt-ai rss rule set my-show --enabled true
```

If `rss rule matches` is empty although articles should match: check that the
feed has articles and `has_error` is false (`rss list --with-articles`), that
the rule's `affected_feeds` is not empty (`rss rule list`), and try the
pattern without the episode filter.

`last_match_at` in `rss rule list` is the publication time of the last article
a rule matched, not the moment it matched.

## Paths in the RSS tree

Feeds and folders are addressed by path. Folders are separated by a backslash:
`Shows\My Feed`. Quote such a path with single quotes in a shell. A feed added
without `--path` gets its URL as its path.
