---
name: qbt-ai
description: Manage a qBittorrent 5.x instance (including qbittorrent-nox and seedboxes) with the qbt-ai command-line tool. Use when the user wants to add a torrent or magnet link and know when it finishes, list or inspect torrents, find out why a download is stuck or errored, free disk space by removing torrents, organize torrents with categories and tags, set speed or seeding limits, automate downloads with RSS feeds and rules, search with qBittorrent's search plugins, or read or change qBittorrent settings.
---

# qbt-ai

`qbt-ai` is a command-line client for the qBittorrent WebUI API, built to be
driven by an agent:

- Every command prints exactly one JSON object on stdout. Nothing is ever asked
  interactively.
- A failure is also JSON: `{"error": {"code", "message", "hint", "details"}}`,
  with a matching non-zero exit code. `hint` says what to do next; read it
  before guessing.
- Destructive commands change nothing until they are run with `--yes`, and
  every command that changes something accepts `--dry-run`.

This file covers how to work with the tool. The full command reference lives in
the tool itself and is always current:

```
qbt-ai schema --summary               # every command, one line each
qbt-ai schema torrent add --brief     # description, arguments, flags, examples: enough to call it
qbt-ai schema torrent list            # the same plus the schema of the output fields
```

Run `qbt-ai schema <command> --brief` before the first use of a command that
takes arguments or flags, and do not guess flag names. Leave `--brief` off when
you need to know what the fields of the result mean. Plain reads such as
`status`, `category list`, or `transfer limits get` need no lookup. The output
is one long line of JSON: do not cut it with `head`.

## 1. Check the connection first

```
qbt-ai status
```

Success returns `app_version`, `connection_status`, speeds, `free_space`, and
`torrent_count`, and proves that the address and credentials work. If it fails:

| `error.code` | What it means | What to do |
|---|---|---|
| (command not found) | The tool is not installed | Ask the user to install it: `go install github.com/volkantasci/qbt-ai/cmd/qbt-ai@latest`, or a binary from the project's GitHub releases |
| `config_error` | No address or credentials are configured | Ask the user for the WebUI address and an API key (qBittorrent 5.2+: Options > WebUI) or a username and password. Then store them, see below |
| `unreachable` | Nothing answers at the address | Check the address with `qbt-ai config show`; ask the user whether qBittorrent is running |
| `auth_failed` | The key or password is wrong | Ask the user for the right one. Do not retry: qBittorrent bans the address after a few failures |
| `forbidden` | The address is banned after failed logins | Tell the user; the ban expires on its own (one hour by default) |
| `unsupported` | The server is older than qBittorrent 5.0 | Tell the user it needs an upgrade |

Store a connection once, as a profile. Put the secret in a file rather than on
the command line:

```
qbt-ai config set home --url http://localhost:8080 --api-key-file ~/.config/qbt-ai/home.key
qbt-ai status
```

The environment works too (`QBT_AI_URL`, `QBT_AI_API_KEY`, or
`QBT_AI_USERNAME` with `QBT_AI_PASSWORD`). With several servers, select one
with `--profile NAME`. `qbt-ai config show` prints what is configured, with
secrets redacted.

## 2. Reading the output

- Sizes are bytes. Speeds and speed limits are bytes per second. Durations are
  seconds in fields ending in `_seconds`. Times are RFC 3339 UTC in fields
  ending in `_at`. `progress` runs from 0 to 1.
- `null` means unknown, not applicable, or unlimited. For example
  `eta_seconds: null` means there is no estimate, and `dl_limit: null` means
  no limit.
- Lists are always arrays. `count` is the number of items in the document.
- `torrent list` returns at most 50 torrents by default. `total` is how many
  match; when `offset + count < total`, fetch the next page with `--offset`.
- Keep output small with `--fields`:
  `qbt-ai torrent list --fields hash,name,state,progress,eta_seconds`.

Convert bytes and seconds to readable units when reporting to the user, and
pass plain numbers back to the tool: suffixes such as `1M` are rejected. When
the user says "2 MB/s" or "10 GB", use binary units as qBittorrent's own
interface does (1 KB/s = 1024 and 1 MB/s = 1048576 bytes per second, so
2 MB/s is 2097152), and say which value you set.

## 3. Selecting torrents

Every command that acts on torrents takes the same selectors:

| Selector | Selects |
|---|---|
| `<hash>...` | Torrents by hash. Any unique prefix works, for example `8c2127` |
| `--filter STATE` | A state group: `downloading`, `seeding`, `completed`, `stopped`, `running`, `active`, `inactive`, `stalled`, `stalled_downloading`, `stalled_uploading`, `checking`, `moving`, `errored` |
| `--category NAME`, `--tag NAME` | Torrents in a category or with a tag (an empty value selects those without one) |
| `--name TEXT` | Torrents whose name contains TEXT, ignoring case |
| `--all` | Everything |

Selectors combine with AND. The user usually names a torrent by its title, so
start with `qbt-ai torrent list --name "ubuntu" --fields hash,name,state` and
use the hash from then on.

Naming torrents by hash runs immediately. Selecting them any other way is a
bulk operation and needs `--yes`, because a wrong filter could hit far more
than intended.

## 4. Safety rules

1. **Preview before anything destructive.** Run the command with `--dry-run`
   first. The result lists exactly what would be affected. Show that list to
   the user, with names and sizes, and wait for their answer before running it
   with `--yes`. If the user has already approved that exact scope ("delete
   everything in category X, files included"), still run the dry run, and go
   ahead only if the preview is what they described; stop and ask if it holds
   anything they did not mention.
2. **Deleting files needs explicit approval.** `torrent delete --delete-files`
   erases downloaded data for good. Only add `--delete-files` when the user
   has said, in this conversation, that the files should go. Without that
   flag, `torrent delete` removes the torrent and keeps the data.
3. **`confirmation_required` is a stop sign, not an obstacle.** It means
   nothing was changed. Do not answer it by simply adding `--yes`: read
   `error.details` and check that it is what the user asked for.
   - A setting the user asked for, directly ("limit downloads to 2 MB/s") or
     as an unavoidable part of the job ("set up RSS automation" needs the RSS
     switches on), is approved: apply it with `--yes` and say what you changed.
   - A setting you want to change as a means to something else (turning DHT on
     to help a stuck torrent, raising queue limits) is your idea, not theirs:
     show the dry run and ask first. A general "fix it if you can" does not
     cover a change that affects every torrent.
   - Deleting and shutting down always need their word.
4. **Never show credentials.** Do not pass `--show-secrets` or `--reveal`
   unless the user asks for the value, and do not repeat keys, passwords, or
   cookie values in your replies. Ask the user for credentials; never guess.
5. **Search plugins are code.** `search plugin install` makes qBittorrent run a
   Python file. Install official ones (`--official`) when search is asked for,
   and anything else only when the user names it.

## 5. Workflows

### Add a torrent and wait for it

```
qbt-ai torrent add "magnet:?xt=urn:btih:..." --category linux
qbt-ai wait <hash> --until completed --timeout 3600
```

`torrent add` takes magnet links, `.torrent` URLs, and local `.torrent` files,
and returns the hash of each in `hashes`. Quote magnet links, or the shell cuts
them at `&`. A source that is already present comes back as `duplicate`. To
choose where the data goes, pass `--save-path`; `--category` alone uses the
category's path only on servers that add torrents with automatic management.

`wait` blocks until the condition holds, so do not poll `torrent list` in a
loop. Conditions: `metadata`, `completed`, `seeding`, `stopped`, `removed`,
`state:NAME`. It ends in one of three ways:

- success: `torrents[].save_path` is the directory on the server and
  `content_path` is the torrent's folder (or its file, if it has only one).
  `elapsed_seconds: 0` with `progress: 1` means it was already complete;
- `timeout`: `error.details.torrents` has the last state. If `progress` is
  moving, wait again with a larger `--timeout`. If not, diagnose (next section);
- `wait_failed`: the torrent cannot get there (errored, files missing, removed,
  or stopped). The hint names the fix.

To download only some files: add with `--stopped`, wait for `metadata`, set
`torrent files set-priority <hash> --index ... --priority skip`, then
`torrent start <hash>`.

### Find out why a torrent is not progressing

```
qbt-ai torrent show <hash>
```

This returns the state, seeds and peers, availability, and every tracker with
its `status` and `message`. Read it as follows, and see
[references/torrent-states.md](references/torrent-states.md) for every state:

| What you see | Meaning | Next step |
|---|---|---|
| `state: metaDL` for a long time | The magnet has not found a peer with the metadata | Check the trackers; ask for a `.torrent` file or another source |
| `state: stalledDL`, `num_seeds: 0`, `availability` below 1 or `null` | Nobody connected has the whole thing | Nothing to fix locally. `torrent reannounce <hash>`, then tell the user the swarm is incomplete |
| A tracker with `status: not_working` and a `message` | The tracker rejects or cannot be reached | Report the message; it often says "unregistered torrent" or names an auth problem |
| `state: stoppedDL` | It is paused | `torrent start <hash>`, then look again: a started torrent can still turn out to be stalled |
| No tracker is `working`, and `** [DHT] **`, `** [PeX] **`, `** [LSD] **` are `disabled` | The torrent has no way to find peers | `qbt-ai app prefs get dht pex lsd`. If they are off, tell the user and offer to turn them on (`app prefs set dht=true pex=true lsd=true`); that is their decision. A private torrent never uses them and needs a working tracker |
| `state: queuedDL` | Waiting behind the queue limit | `torrent queue top <hash>`, or `torrent set <hash> --force-start true` |
| `state: error` | A disk or permission problem | `qbt-ai log main --levels warning,critical`, then `status` for `free_space` |
| `state: missingFiles` | The data is gone from disk | Restore it or `torrent move` to where it is, then `torrent recheck <hash>` |
| `connection_status: firewalled` in `status` | No incoming connections | Downloads still work, more slowly. Mention port forwarding to the user. It does not explain a torrent with no peers at all |

`qbt-ai torrent list --filter errored` and `--filter stalled_downloading` find
the problem torrents in one call. `torrent reannounce` succeeding only means
the request was sent; read `torrent show` again to see whether a tracker
answered.

### Free disk space

1. `qbt-ai status` for `free_space`.
2. List candidates, largest first, and let the user choose:
   `qbt-ai torrent list --filter completed --sort size --reverse --fields hash,name,size,ratio,completed_at,category`
3. Preview: `qbt-ai torrent delete <hash>... --delete-files --dry-run`
4. Show the user the names and the total size. Only after they agree:
   `qbt-ai torrent delete <hash>... --delete-files --yes`

Without `--delete-files` no space is freed. Deleting is permanent; never
choose what to delete on the user's behalf. Add up the sizes of the candidates
and compare them with `free_space`: if removing all of them would barely
matter, say so instead of presenting a list. Take names and sizes for your
report from the dry run; the result of the real run lists only the hashes.
Afterwards `qbt-ai wait <full hash>... --until removed` confirms the torrents
are gone and `qbt-ai app ls <directory>` confirms the files are; `free_space`
moves for other reasons too and proves nothing.

### Organize with categories and tags

A category can carry a save path; a torrent has at most one category and any
number of tags.

```
qbt-ai category list
qbt-ai category create movies --save-path /downloads/movies
qbt-ai torrent set <hash> --set-category movies
qbt-ai torrent tag add <hash> --tags keep,4k
```

`--category` selects torrents and `--set-category` assigns. In the same way
`--tag` selects and `--tags` is the list to apply. Removing a category or
deleting a tag never removes torrents.

To move torrents into a category **together with their files**:

```
qbt-ai torrent list --category linux --filter completed --fields hash,name,save_path
qbt-ai torrent set <hash>... --set-category archive --auto-tmm true
qbt-ai torrent list <hash>... --fields name,state,category,save_path
```

Take the hashes first and use them for every later step: once the category
has changed, `--category linux` no longer selects those torrents. Files follow
a category's save path only while automatic management is on, which is what
`--auto-tmm true` does. Run the last command a few seconds later: `save_path`
shows the new location, and `state: moving` means files are still being
transferred. `qbt-ai app ls /downloads/archive` shows the files themselves. To put files somewhere without involving categories, use
`torrent move <hash> --to PATH` (it turns automatic management off). Paths are
the server's: check them with `qbt-ai app ls /downloads`.

### Automate downloads with RSS

```
qbt-ai rss list                                   # feeds, and the two switches below
qbt-ai rss rule list                              # rules that already exist
qbt-ai app prefs set rss_processing_enabled=true rss_auto_downloading_enabled=true --yes
qbt-ai rss feed add https://example.org/feed.xml --path Shows
qbt-ai rss list --with-articles                   # about 5 seconds later: articles, has_error
qbt-ai category create tv --save-path /downloads/tv
qbt-ai rss rule set my-show --must-contain "My Show*1080p" --feed Shows \
    --category tv --save-path /downloads/tv --enabled false
qbt-ai rss rule matches my-show                   # which current articles the rule catches
qbt-ai rss rule set my-show --enabled true        # only once the matches are right
qbt-ai torrent list --category tv --fields hash,name,state,save_path
```

- Look at `rss rule list` before turning `rss_auto_downloading_enabled` on:
  that switch activates every enabled rule that already exists, not just yours.
- Create the rule disabled, check it, then enable it. A rule downloads every
  unread article it matches the moment it is enabled, so a pattern that is too
  wide fetches things nobody asked for. `rss rule matches` works on a disabled
  rule and shows exactly what it would take.
- Give the rule `--save-path` when the files should go somewhere particular.
  The category's own path is used only on servers that add torrents with
  automatic management, so `--category` alone often leaves files in the
  default directory. Check `save_path` of what arrived.
- Nothing downloads unless `auto_downloading_enabled` is true, the rule is
  enabled, and the rule has at least one feed.

The pattern syntax is in [references/rss-rules.md](references/rss-rules.md).

### Search

```
qbt-ai search plugin list
qbt-ai search plugin install --official piratebay limetorrents   # only if none is installed
qbt-ai search run "debian 13 netinst" --limit 10
qbt-ai torrent add "<url of the chosen result>"
```

`search run` waits for the search and returns results with the most seeders
first. Without an installed and enabled plugin it fails with `conflict` and
says so; `--official` installs plugins from qBittorrent's own repository by
name and confirms that they loaded. Results come from third-party sites, so
names and sizes are claims: prefer results with many seeders and a size that
is plausible for what the name says, be suspicious of the rest, and let the
user choose.

Which plugins exist, how to search many indexers (including private trackers)
through Jackett, and how to recognize a plugin's error rows are in
[references/search-sources.md](references/search-sources.md).

### Speed limits

```
qbt-ai transfer limits get                         # global limits, regular and alternative
qbt-ai transfer limits set --dl 2097152 --yes      # global download limit: 2 MiB/s
qbt-ai transfer limits set --up unlimited --yes
qbt-ai torrent set <hash> --dl-limit 524288        # one torrent only
qbt-ai transfer alt-speed set on --yes             # switch to the alternative limits
```

"Limit my downloads" means the global limit unless the user names a torrent.
`dl_limit` and `up_limit` in `status` show what is in force right now.

## 6. Things that are easy to get wrong

- **State changes take a second or two to show.** After `torrent start`,
  `stop`, or `set`, use `wait` or re-read; do not conclude from an immediate
  `torrent list` that the command failed. The same goes for `free_space` after
  a delete.
- **To confirm a removal,** `qbt-ai wait <full hash> --until removed` succeeds
  as soon as the torrent is gone, including when it already is.
- **A magnet without metadata has no sizes yet.** `size`, `total_size`, and
  `amount_left` are `null` until `has_metadata` is true.
- **`count: 0` on a bulk command means the selector matched nothing.** It is a
  success, and nothing was done.
- **Settings are qBittorrent's own names.** `qbt-ai app prefs get save_path`
  reads one, `app prefs set key=value --yes` writes it, and the tool rejects
  unknown keys. Common ones are in
  [references/preferences.md](references/preferences.md).
- **`unsupported` means the server is too old for that command.** The error
  names the version. Use what it suggests instead, or tell the user.
- **`--human` prints tables for people.** For your own work, read the JSON.
