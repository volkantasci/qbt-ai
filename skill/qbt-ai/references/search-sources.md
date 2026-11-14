# Search sources

qBittorrent searches through plugins: small Python files that it runs on the
server, one per site. `qbt-ai search run` uses whichever plugins are installed
and enabled. A fresh `qbittorrent-nox` has none, and then `search run` fails
with `conflict` and says so.

```
qbt-ai search plugin list
qbt-ai search plugin install --official piratebay limetorrents
qbt-ai search run "debian 13 netinst" --limit 10
```

`search plugin install` waits until qBittorrent has loaded each plugin and
returns their versions in `result.installed`. If a plugin never shows up it
fails with `timeout` and lists it in `details.missing`; qBittorrent itself
gives no reason, so check the name or URL and that the server has internet
access and Python.

## Official plugins

`--official` takes names from qBittorrent's own plugin repository:

| Name | Searches |
|---|---|
| `piratebay` | The Pirate Bay, through its `apibay.org` API |
| `limetorrents` | LimeTorrents |
| `torlock` | TorLock |
| `torrentproject` | TorrentProject |
| `solidtorrents` | Solid Torrents |
| `torrentscsv` | Torrents-CSV, an open database of torrents |
| `eztv` | EZTV (TV shows) |
| `jackett` | Every indexer configured in the user's Jackett server (see below) |

Any other plugin is installed by the URL of its `.py` file. That is
third-party code running on the user's server: install it only when the user
names it.

Install what the user asks for. If they only say "set up search", propose two
or three general ones (for example `piratebay`, `limetorrents`,
`torrentscsv`) and let them decide.

## Using several sources

- `--plugins a,b` restricts a search to some plugins; `--plugins all` includes
  disabled ones. `--category` takes an id from `search plugin list`
  (`movies`, `tv`, `software`, ...); not every plugin supports every category.
- A plugin whose site is down or blocked for the server returns nothing and
  reports no error. When one plugin yields no results for a common query,
  search with another before concluding that nothing exists.
- `search plugin disable NAME` takes a broken plugin out of the default set
  without removing it.

## Jackett: many indexers through one plugin

[Jackett](https://github.com/Jackett/Jackett) is a separate service that
queries hundreds of indexers, including private trackers the user has
accounts on, and presents them through one API. With the `jackett` plugin,
`qbt-ai search run` searches all of them at once. It is the best source when
the user wants wide or private coverage; it needs a Jackett server and one
manual step.

What the user has to provide:

1. A running Jackett (default port 9117) with the indexers they want added in
   its web interface.
2. Jackett's API key, shown at the top of that interface.

Then:

```
qbt-ai search plugin install --official jackett
```

Installing creates the plugin's configuration file on the qBittorrent server,
next to the plugin: `nova3/engines/jackett.json` under qBittorrent's data
directory (in the official Docker image
`/config/qBittorrent/data/nova3/engines/jackett.json`):

```json
{
    "api_key": "YOUR_API_KEY_HERE",
    "thread_count": 20,
    "tracker_first": false,
    "url": "http://127.0.0.1:9117"
}
```

`api_key` and `url` must be set in that file. **`qbt-ai` cannot do this:** the
qBittorrent API gives no access to it. Ask the user to edit the file on the
server, or do it yourself only if you have been given shell access to that
machine and the user agrees. `url` is the address of Jackett *as seen from the
qBittorrent server*: when qBittorrent runs in a container, `127.0.0.1` is the
container itself, so use the Jackett container's name or the host's address.
`tracker_first: true` puts the indexer's name at the start of each result
name.

Check the setup with a search:

```
qbt-ai search run "ubuntu" --plugins jackett --limit 5
```

The plugin reports its own problems as a single fake result. A result whose
`name` starts with `Jackett:` and whose `size` and `seeders` are `null` is an
error message, not a torrent:

| `name` starts with | Meaning |
|---|---|
| `Jackett: api key error!` | `api_key` in `jackett.json` is missing or wrong. The message contains the file's path |
| `Jackett: connection error ...` | qBittorrent cannot reach Jackett at `url`, or one indexer failed |
| `Jackett: malformed configuration file!` | `jackett.json` is not valid JSON |

Never present such a row to the user as a search hit.

## Adding a result

- A result `url` that is a magnet link or a direct `.torrent` URL goes to
  `qbt-ai torrent add "<url>"`, which returns the hash.
- A Jackett result is either a magnet link or a URL on the Jackett server.
  Try `qbt-ai torrent add "<url>"` first. If its entry comes back `failed` or
  stays `pending`, use `qbt-ai search download "<url>" --plugin jackett`,
  which lets the plugin fetch it. That command cannot return the hash: find
  the torrent with `qbt-ai torrent list --sort added_at --reverse --limit 1`.
- Jackett result URLs contain the Jackett API key. Use them, but do not print
  them in your reply; show the user names, sizes, and seeders instead.

## Judging results

Results are what the site claims. Prefer many seeders and a size that fits the
name; be wary of a tiny "full movie" or a 4 GB "netinst". Show the user the
few best candidates with size and seeders and let them choose, unless they
asked you to pick.
