# Common qBittorrent preferences

`qbt-ai app prefs get <key>...` reads preferences and
`qbt-ai app prefs set key=value... --yes` changes them. The keys and units
below are qBittorrent's own, not qbt-ai's, so their units differ from the rest
of the tool: read the unit column.

`app prefs set` rejects unknown keys and values of the wrong type, and its
`--dry-run` shows each key's current and new value. Show that to the user
before changing settings.

For global speed limits and alternative speed mode, prefer the dedicated
commands (`transfer limits set`, `transfer alt-speed set`), which take bytes
per second like everything else.

## Saving

| Key | Type | Meaning |
|---|---|---|
| `save_path` | text | Default directory for downloads |
| `temp_path_enabled`, `temp_path` | bool, text | Keep incomplete downloads in a separate directory |
| `auto_tmm_enabled` | bool | New torrents use automatic management (the category decides the path). While false, a category's save path is not applied to new torrents: pass `--save-path` when adding or in an RSS rule |
| `use_subcategories` | bool | Allow category names with `/` |
| `preallocate_all` | bool | Allocate full file size up front |
| `incomplete_files_ext` | bool | Add `.!qB` to unfinished files |
| `add_stopped_enabled` | bool | Add new torrents stopped |
| `torrent_content_layout` | text | `Original`, `Subfolder`, or `NoSubfolder` |
| `excluded_file_names_enabled`, `excluded_file_names` | bool, text | Never download files matching these patterns (one per line) |

## Queueing

| Key | Type | Meaning |
|---|---|---|
| `queueing_enabled` | bool | Limit how many torrents are active at once |
| `max_active_downloads` | number | Downloading at once; -1 for no limit |
| `max_active_uploads` | number | Seeding at once; -1 for no limit |
| `max_active_torrents` | number | Active in total; -1 for no limit |
| `dont_count_slow_torrents` | bool | Do not count slow torrents against the limits |

## Seeding limits (global)

| Key | Type | Meaning |
|---|---|---|
| `max_ratio_enabled`, `max_ratio` | bool, number | Stop seeding at this upload/download ratio |
| `max_seeding_time_enabled`, `max_seeding_time` | bool, **minutes** | Stop seeding after this long |
| `max_inactive_seeding_time_enabled`, `max_inactive_seeding_time` | bool, **minutes** | Stop seeding after this long without activity |
| `max_ratio_act` | number | What happens at the limit: 0 stop, 1 remove, 2 enable super seeding, 3 remove with files |

Per-torrent limits are set with `torrent set --ratio-limit`,
`--seeding-time-limit` (seconds), and `--share-limit-action`.

`max_ratio_act` 1 and 3 delete torrents automatically. Treat changing it like
a deletion: only with the user's explicit approval.

## Speed

| Key | Type | Meaning |
|---|---|---|
| `dl_limit`, `up_limit` | bytes per second | Global limits; 0 for none |
| `alt_dl_limit`, `alt_up_limit` | bytes per second | Alternative limits |
| `scheduler_enabled` | bool | Switch to alternative limits on a schedule |
| `schedule_from_hour`, `schedule_from_min`, `schedule_to_hour`, `schedule_to_min` | numbers | The schedule's time window |
| `scheduler_days` | number | 0 every day, 1 weekdays, 2 weekends, 3 to 9 Monday to Sunday |

## Connection

| Key | Type | Meaning |
|---|---|---|
| `listen_port` | number | Port for incoming connections |
| `upnp` | bool | Ask the router to forward the port |
| `max_connec`, `max_connec_per_torrent` | number | Connection limits |
| `dht`, `pex`, `lsd` | bool | Peer discovery mechanisms |
| `encryption` | number | 0 prefer, 1 require, 2 disable |
| `anonymous_mode` | bool | Hide client identity where possible |
| `current_network_interface` | text | Bind to an interface id from `qbt-ai app interfaces` (for a VPN); empty for any |

## RSS

| Key | Type | Meaning |
|---|---|---|
| `rss_processing_enabled` | bool | Fetch feeds |
| `rss_auto_downloading_enabled` | bool | Apply auto-download rules |
| `rss_refresh_interval` | **minutes** | How often feeds are fetched |
| `rss_max_articles_per_feed` | number | Articles kept per feed |

## Finding other keys

`qbt-ai app prefs get` with no arguments lists all of them (about 240). When a
key is unknown, the error's hint lists similarly named keys. Secret values
(passwords, the API key) are shown as `<redacted>`; do not ask for them with
`--show-secrets` unless the user wants the value.
