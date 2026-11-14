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
qbt-ai schema --summary        # every command, one line each
qbt-ai schema torrent add      # arguments, flags, output schema, examples of one command
qbt-ai schema rss              # the same for a whole group
```

Run `qbt-ai schema <command>` before using a command for the first time. Do not
guess flag names.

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

Environment variables work too: `QBT_AI_URL`, `QBT_AI_API_KEY` (or
`QBT_AI_USERNAME` and `QBT_AI_PASSWORD`). With several servers, select one with
`--profile NAME`. `qbt-ai config show` prints what is configured, with secrets
redacted.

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
pass plain numbers back to the tool: `--dl-limit 1048576` is 1 MiB/s. Suffixes
such as `1M` are rejected.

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
   with `--yes`.
2. **Deleting files needs explicit approval.** `torrent delete --delete-files`
   erases downloaded data for good. Only add `--delete-files` when the user
   has said, in this conversation, that the files should go. Without that
   flag, `torrent delete` removes the torrent and keeps the data.
3. **`confirmation_required` is a stop sign, not an obstacle.** It means
   nothing was changed. Do not answer it by simply adding `--yes`: read
   `error.details`, check that it is what the user asked for, and confirm with
   them when it deletes, shuts down, or changes settings.
4. **Never show credentials.** Do not pass `--show-secrets` or `--reveal`
   unless the user asks for the value, and do not repeat keys, passwords, or
   cookie values in your replies. Ask the user for credentials; never guess.
5. **Search plugins are code.** `search plugin install` makes qBittorrent run a
   Python file. Install only what the user names.

## 5. Workflows

### Add a torrent and wait for it

```
qbt-ai torrent add "magnet:?xt=urn:btih:..." --category linux
qbt-ai wait <hash> --until completed --timeout 3600
```

`torrent add` takes magnet links, `.torrent` URLs, and local `.torrent` files,
and returns the hash of each in `hashes`. Quote magnet links, or the shell cuts
them at `&`. A source that is already present comes back as `duplicate`.

`wait` blocks until the condition holds, so do not poll `torrent list` in a
loop. Conditions: `metadata`, `completed`, `seeding`, `stopped`, `removed`,
`state:NAME`. It ends in one of three ways:

- success: `torrents[].content_path` is where the data is on the server;
- `timeout`: `error.details.torrents` has the last state. If `progress` is
  moving, wait again with a larger `--timeout`. If not, diagnose (next section);
- `wait_failed`: the torrent cannot get there (errored, files missing, removed,
  or stopped). The hint names the fix.

To look inside a magnet before committing to it (name, size, file list):
`qbt-ai torrent metadata fetch "<magnet>" --timeout 60` (qBittorrent 5.2+).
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
| `state: stalledDL`, `num_seeds: 0`, `availability` below 1 | Nobody connected has the whole thing | Nothing to fix locally. `torrent reannounce <hash>`, then tell the user the swarm is incomplete |
| A tracker with `status: not_working` and a `message` | The tracker rejects or cannot be reached | Report the message; it often says "unregistered torrent" or names an auth problem |
| `state: stoppedDL` | It is paused | `torrent start <hash>` |
| `state: queuedDL` | Waiting behind the queue limit | `torrent queue top <hash>`, or `torrent set <hash> --force-start true` |
| `state: error` | A disk or permission problem | `qbt-ai log main --levels warning,critical`, then `status` for `free_space` |
| `state: missingFiles` | The data is gone from disk | Restore it or `torrent move` to where it is, then `torrent recheck <hash>` |
| `connection_status: firewalled` in `status` | No incoming connections | Downloads still work, more slowly. Mention port forwarding to the user |

`qbt-ai torrent list --filter errored` and `--filter stalled_downloading` find
the problem torrents in one call.

### Free disk space

1. `qbt-ai status` for `free_space`.
2. List candidates, largest first, and let the user choose:
   `qbt-ai torrent list --filter completed --sort size --reverse --fields hash,name,size,ratio,completed_at,category`
3. Preview: `qbt-ai torrent delete <hash>... --delete-files --dry-run`
4. Show the user the names and the total size. Only after they agree:
   `qbt-ai torrent delete <hash>... --delete-files --yes`

Without `--delete-files` no space is freed. Deleting is permanent; never
choose what to delete on the user's behalf.

### Organize with categories and tags

A category can carry a save path; a torrent has at most one category and any
number of tags.

```
qbt-ai category list
qbt-ai category create movies --save-path /downloads/movies
qbt-ai torrent set <hash> --set-category movies
qbt-ai torrent tag add <hash> --tags keep,4k
```

`--category` selects torrents and `--set-category` assigns, so
`qbt-ai torrent set --category old --set-category archive --yes` moves a whole
category. In the same way `--tag` selects and `--tags` is the list to apply.
Files only follow a category's save path for torrents with automatic management
on (`torrent set <hash> --auto-tmm true`); otherwise move them with
`torrent move <hash> --to PATH`. Paths are the server's: check them with
`qbt-ai app ls /downloads`. Removing a category or deleting a tag never removes
torrents.

### Automate downloads with RSS

```
qbt-ai rss list                                   # also shows the two switches below
qbt-ai app prefs set rss_processing_enabled=true rss_auto_downloading_enabled=true --yes
qbt-ai rss feed add https://example.org/feed.xml --path Shows
qbt-ai rss list --with-articles                   # after a few seconds: articles, has_error
qbt-ai rss rule set my-show --must-contain "My Show*1080p" --feed Shows --category tv
qbt-ai rss rule matches my-show                   # which current articles the rule catches
```

Nothing downloads unless `auto_downloading_enabled` is true, the rule is
enabled, and the rule has at least one feed. Always run `rss rule matches`
before telling the user a rule works. The pattern syntax is in
[references/rss-rules.md](references/rss-rules.md).

### Search

```
qbt-ai search plugin list
qbt-ai search run "debian 13 netinst" --limit 10
qbt-ai torrent add "<url of the chosen result>"
```

`search run` waits for the search and returns results with the most seeders
first. Without an installed and enabled plugin it fails with `conflict` and
says so. Results come from third-party sites: show the user the candidates and
let them choose.

## 6. Things that are easy to get wrong

- **State changes take a second or two to show.** After `torrent start`,
  `stop`, or `set`, use `wait` or re-read; do not conclude from an immediate
  `torrent list` that the command failed.
- **`count: 0` on a bulk command means the selector matched nothing.** It is a
  success, and nothing was done.
- **Settings are qBittorrent's own names.** `qbt-ai app prefs get save_path`
  reads one, `app prefs set key=value --yes` writes it, and the tool rejects
  unknown keys. Common ones are in
  [references/preferences.md](references/preferences.md).
- **`unsupported` means the server is too old for that command.** The error
  names the version. Use what it suggests instead, or tell the user.
- **With password login, each command is its own session.** That is fine
  except for `sync maindata --rid` (always a full snapshot) and, before 5.3,
  the step-by-step `search start` (use `search run`).
- **Use `--human` only when the user wants to read a table themselves.** For
  your own work, read the JSON.
