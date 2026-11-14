# qbt-ai design

Status: **approved on 2026-11-14.** Command names and the output contract
are the expensive things to change later; changing either after this point
needs a new approval.

`qbt-ai` is a command-line client for the qBittorrent 5.x WebUI API whose
primary user is a language model. One question decides every choice below: can
an agent that reads the output pick its next step without running another
command or guessing?

## 1. Decisions taken

These are the choices made where the brief left room. All seven were approved
as written.

1. **Output field names are ours, not qBittorrent's.** qBittorrent returns
   `dlspeed`, `added_on` (Unix time), `eta: 8640000` (meaning "unknown"),
   `tags: "a, b"` (one string), and limits where `-1` and `-2` are magic
   values. `qbt-ai` emits `dl_speed`, `added_at` (RFC 3339), `eta_seconds:
   null`, `tags: ["a","b"]`, and `null` plus a `*_mode` field in place of the
   magic numbers. The cost is a mapping layer; the benefit is that the contract
   does not move when qBittorrent renames a field.
2. **What counts as a "bulk operation".** A torrent command is bulk when its
   targets come from `--all`, `--filter`, `--category`, `--tag`, or `--name`,
   that is, when the agent did not name each target. Bulk mutations need
   `--yes`. A mutation that names its targets by hash runs without `--yes`,
   except the commands in the "always" list in section 6.
3. **Every setting change needs `--yes`**, including the small reversible ones
   (`transfer limits set`, `transfer alt-speed set`). This follows your rule
   literally. The alternative is to exempt those two; I kept them in because
   one rule with no exceptions is easier for an agent to predict.
4. **Minimum server version is qBittorrent 5.0.0** (WebAPI 2.11.2). Commands
   that need a newer endpoint fail with `unsupported` and name the version.
   API-key authentication needs 5.2.0 or later, because that is when the
   server gained it.
5. **`app api-key rotate` is the one command that can print a credential**,
   and only with `--reveal`. With `--save` it writes the new key into the
   active profile and prints nothing secret. With neither flag it refuses,
   since rotating a key and discarding it would lock the profile out.
6. **`--help` prints text, not JSON.** It is the only output that is not a
   JSON document. Agents use `qbt-ai schema`, which carries the same
   information as data.
7. **One extra selector, `--name`** (case-insensitive substring), on top of the
   ones you listed. Agents are usually told "the Ubuntu torrent", not a hash.

### Changes agreed after approval

Four things changed during or after implementation. Each was raised and
decided before it was built.

1. **`torrent set` assigns a category with `--set-category`.** The draft wrote
   `torrent set <sel> --category X`, but `--category` is the selector on every
   targeting command. With a separate flag, `torrent set --category movies
   --set-category archive --yes` moves a whole category.
2. **`torrent peers add` takes peers with `--peer ip:port`** (repeatable)
   instead of positionally, so that positional arguments are hashes on every
   targeting command and the shared selectors work here too.
3. **Password login stays stateless, and that has a cost.** qBittorrent keeps
   two things per login session: what `sync/maindata` last sent (all versions)
   and search jobs (before 5.3). An API key has one lasting session; a
   password login made for one command does not. So with password login
   `sync maindata --rid` and `sync peers --rid` always return full snapshots
   (correct, not incremental, with the reason on stderr), and on servers older
   than 5.3 `search start` fails with `unsupported` and points at `search
   run`, which is a single invocation and works everywhere. The alternative,
   caching the session cookie on disk, was rejected to keep "nothing is cached
   on disk" true.

4. **`search plugin install` gained `--official` and checks its own result.**
   `--official piratebay jackett` installs plugins from qBittorrent's plugin
   repository by name. Because qBittorrent answers "ok" for a source it then
   fails to install, the command waits until each plugin is in the plugin
   list (`--timeout`, default 30 seconds) and fails with `timeout` otherwise.

## 2. Command tree

Nouns are singular and each operation has exactly one spelling; there are no
aliases. `<sel>` means the shared torrent selectors from section 5.

```
qbt-ai
├── schema [command...]          command tree, flags, output schemas, error codes
├── version                      tool version (no network)
├── status                       reachable? authenticated? versions, connection, totals
├── wait <sel> --until ...       block until torrents reach a condition
├── config
│   ├── show                     effective configuration, secrets redacted
│   ├── path                     where the config file is
│   ├── set <profile>            create or update a profile
│   ├── remove <profile>         (--yes)
│   └── use <profile>            set the default profile
├── app
│   ├── info                     versions, build, process, default save path
│   ├── shutdown                 (--yes)
│   ├── prefs get [key...]
│   ├── prefs set key=value...   (--yes)
│   ├── cookies list | set       (set: --yes)
│   ├── api-key rotate | delete  (--yes)
│   ├── interfaces [--addresses IFACE]
│   ├── ls <path>                directory listing on the server
│   ├── free-space <path>
│   ├── test-email
│   └── clientdata get | set
├── transfer
│   ├── info
│   ├── limits get | set         (set: --yes)
│   ├── alt-speed get | set on|off   (set: --yes)
│   ├── pause | resume           whole session (pause: --yes)
│   └── ban-peers <ip:port>...   (--yes)
├── torrent
│   ├── list [<sel>]             filter, sort, paginate, pick fields
│   ├── count
│   ├── show <sel>               full detail for one or more torrents
│   ├── add <magnet|url|file>... 
│   ├── start | stop <sel>
│   ├── delete <sel> [--delete-files]    (--yes, always)
│   ├── move <sel> --to PATH
│   ├── recheck | reannounce <sel>
│   ├── rename <hash> <name>
│   ├── set <sel> [--set-category ...] [--up-limit ...] [--auto-tmm ...] ...
│   ├── queue top|bottom|up|down <sel>
│   ├── tag add|remove|set <sel> --tags a,b
│   ├── files list | set-priority | rename | download   <hash>
│   ├── trackers list | add | edit | remove             <hash>
│   ├── webseeds list | add | edit | remove             <hash>
│   ├── peers list <hash> | add <sel> --peer ip:port...
│   ├── pieces <hash> [--states] [--hashes] [--availability]
│   ├── export <hash> --output FILE
│   ├── metadata fetch | parse | save
│   └── ssl get | set <hash>
├── category list | create | edit | remove      (remove: --yes)
├── tag list | create | delete                  (delete: --yes)
├── rss
│   ├── list [--with-articles]
│   ├── feed add | set-url | set-interval
│   ├── folder add
│   ├── move | refresh | mark-read
│   ├── remove <path>            (--yes)
│   └── rule list | set | rename | clone | matches | export
│       rule remove | import     (--yes)
├── search
│   ├── run <pattern>            start, wait, return results, clean up
│   ├── start | status | results | stop | delete    low-level job control
│   ├── download <url> --plugin NAME
│   └── plugin list | install | enable | disable | update
│       plugin uninstall         (--yes)
├── log main | peers
├── sync maindata | peers <hash>     incremental state by response id
└── creator add | status | download | delete        torrent creation tasks
```

`docs/coverage.md` maps every one of the 132 endpoints to a command.

### Global flags

| Flag | Environment | Meaning |
|---|---|---|
| `--profile NAME` | `QBT_AI_PROFILE` | Profile from the config file |
| `--url URL` | `QBT_AI_URL` | WebUI base URL, for example `http://localhost:8080` |
| `--api-key KEY` | `QBT_AI_API_KEY` | API key (preferred; qBittorrent 5.2 or later) |
| `--api-key-file PATH` | `QBT_AI_API_KEY_FILE` | Read the API key from a file |
| `--username NAME` | `QBT_AI_USERNAME` | Username for password login |
| `--password PW` | `QBT_AI_PASSWORD` | Password (prefer the environment or a file; flags show up in `ps`) |
| `--password-file PATH` | `QBT_AI_PASSWORD_FILE` | Read the password from a file |
| `--timeout SECONDS` | `QBT_AI_TIMEOUT` | Per-request timeout, default 30 |
| `--insecure` | `QBT_AI_INSECURE` | Skip TLS certificate verification |
| `--config PATH` | `QBT_AI_CONFIG` | Config file, default `~/.config/qbt-ai/config.toml` |
| `--human` | | Table output for people |
| `--verbose` | | Request log on stderr, credentials redacted |

Flags on mutating commands: `--yes` (confirm) and `--dry-run` (resolve
targets, send nothing).

## 3. Output contract

1. Every command writes **exactly one JSON document** to stdout, followed by a
   newline. The top level is always an object, never a bare array or scalar, so
   that fields can be added without breaking readers.
2. A document has an `error` key if and only if the command failed. The exit
   code says the same thing (section 4).
3. Logs, progress, and warnings go to stderr. Stdout is always parseable.
4. Units are fixed by the field name:

   | Kind | Convention | Example |
   |---|---|---|
   | Size | integer bytes | `"size": 1288490188` |
   | Speed, speed limit | integer bytes per second | `"dl_speed": 524288` |
   | Duration | integer seconds, name ends in `_seconds` | `"eta_seconds": 840` |
   | Point in time | RFC 3339 UTC, name ends in `_at` | `"added_at": "2026-11-14T09:30:00Z"` |
   | Fraction | number from 0 to 1 | `"progress": 0.42` |

5. "Unknown", "not applicable", and "unlimited" are `null`. qBittorrent's
   sentinel numbers (`-1`, `-2`, `8640000`) never appear. Where two meanings
   would collapse into one `null`, a sibling field tells them apart, for
   example `"ratio_limit": null, "ratio_limit_mode": "global"`.
6. A list is always an array, including the empty and the single-element case.
   `tags` is an array of strings.
7. Field names are stable. A field is never renamed or removed, and its type
   never changes, within a contract version. `schema` reports
   `contract_version`; adding a field does not bump it.
8. The schemas live in the repository (`schema/`), are embedded in the binary,
   and are served by `qbt-ai schema`. They set `additionalProperties: false`,
   so the contract tests fail if a command emits a field the schema does not
   know.

### Examples

`qbt-ai status`

```json
{
  "reachable": true,
  "authenticated": true,
  "profile": "home",
  "url": "http://localhost:8080",
  "auth_method": "api_key",
  "app_version": "5.3.0",
  "webapi_version": "2.16.2",
  "connection_status": "connected",
  "dht_nodes": 312,
  "dl_speed": 1048576,
  "up_speed": 65536,
  "dl_limit": null,
  "up_limit": 1048576,
  "alt_speed_enabled": false,
  "session_paused": false,
  "free_space": 512110190592,
  "torrent_count": 42
}
```

`qbt-ai torrent list --filter downloading --sort dl_speed --reverse --limit 2 --fields hash,name,state,progress,eta_seconds`

```json
{
  "total": 7,
  "offset": 0,
  "limit": 2,
  "count": 2,
  "torrents": [
    {
      "hash": "8c212779b4abde7c6bc608063a0d008b7e40ce32",
      "name": "debian-13.1.0-amd64-netinst.iso",
      "state": "downloading",
      "progress": 0.42,
      "eta_seconds": 840
    },
    {
      "hash": "2aa4f5a7e209e54b32803d43670971c4c8caaa05",
      "name": "ubuntu-26.04-desktop-amd64.iso",
      "state": "stalledDL",
      "progress": 0.07,
      "eta_seconds": null
    }
  ]
}
```

`total` is how many torrents match, `count` is how many are in this page. An
agent can tell from one response whether there is more to fetch. Without
`--fields`, each torrent has the full field set. `state` keeps qBittorrent's
own state names (`downloading`, `stalledDL`, `stoppedUP`, `metaDL`, `error`,
`missingFiles`, and so on), because those are what its documentation and logs
use.

`qbt-ai torrent add "magnet:?xt=urn:btih:8c21...&dn=debian" --category linux --tags iso,debian`

```json
{
  "action": "torrent.add",
  "dry_run": false,
  "count": 1,
  "hashes": ["8c212779b4abde7c6bc608063a0d008b7e40ce32"],
  "added": [
    {
      "source": "magnet:?xt=urn:btih:8c21...&dn=debian",
      "hash": "8c212779b4abde7c6bc608063a0d008b7e40ce32",
      "status": "added"
    }
  ]
}
```

`add` always returns the hash, so the agent can pass it straight to `wait`.
The hash is computed locally for magnets and `.torrent` files. For a plain
URL, where only the server sees the file, it comes from the server's response
on 5.2 or later, and from comparing the torrent list before and after on
older servers. `status` is `added`, `duplicate`, or `failed`.

`qbt-ai torrent stop 8c2127 2aa4f5` (every mutation has this shape)

```json
{
  "action": "torrent.stop",
  "dry_run": false,
  "count": 2,
  "hashes": [
    "8c212779b4abde7c6bc608063a0d008b7e40ce32",
    "2aa4f5a7e209e54b32803d43670971c4c8caaa05"
  ]
}
```

`qbt-ai wait 8c2127 --until completed --timeout 3600`

```json
{
  "condition": "completed",
  "reached": true,
  "elapsed_seconds": 1284,
  "torrents": [
    {
      "hash": "8c212779b4abde7c6bc608063a0d008b7e40ce32",
      "name": "debian-13.1.0-amd64-netinst.iso",
      "state": "stalledUP",
      "progress": 1,
      "content_path": "/downloads/linux/debian-13.1.0-amd64-netinst.iso"
    }
  ]
}
```

## 4. Errors and exit codes

On failure stdout carries one document of this shape, and the process exits
with the code for `error.code`:

```json
{
  "error": {
    "code": "not_found",
    "message": "no torrent matches hash prefix \"8c21\"",
    "hint": "Run `qbt-ai torrent list --fields hash,name` to see valid hashes.",
    "details": {"selector": "8c21"}
  }
}
```

`code`, `message`, and `hint` are always present. `details` is optional
structured data whose shape depends on the code.

| Exit | Code | When | What the hint tells the agent |
|---|---|---|---|
| 0 | (none) | Success | |
| 1 | `internal` | A bug in `qbt-ai` | Report it; retrying will not help |
| 2 | `invalid_argument` | Unknown flag, bad value, missing argument, no selector | The valid values, or the `schema` call that lists them |
| 3 | `config_error` | No URL, no credentials, unreadable config, unknown profile | Which flag, variable, or file to set |
| 4 | `unreachable` | DNS, connection refused, TLS failure, request timeout | The URL that was tried; check the address and that qBittorrent is running |
| 5 | `auth_failed` | Wrong API key or password | Which method was tried; do not retry in a loop, qBittorrent bans the address after repeated failures |
| 6 | `forbidden` | Address banned, or the server refused a path | Wait out the ban, or pick an allowed path |
| 7 | `not_found` | Hash, category, tag, rule, feed, or search job does not exist | The command that lists valid values |
| 8 | `ambiguous_selector` | A hash prefix matches more than one torrent | `details.candidates` lists them; use a longer prefix |
| 9 | `conflict` | Name already taken, torrent already present, wrong state for the operation | What already exists and how to inspect it |
| 10 | `confirmation_required` | A destructive or bulk operation ran without `--yes` | `details` lists what would be affected; show it to the user, then re-run with `--yes` |
| 11 | `timeout` | `wait` or `search run` ran out of time | `details` has the last observed state; raise `--timeout` or diagnose |
| 12 | `wait_failed` | A waited-on torrent entered `error` or `missingFiles`, or was removed | The diagnostic command to run next |
| 13 | `unsupported` | The server is too old for the command | The required and the detected version |
| 14 | `api_error` | qBittorrent answered with something unexpected | The HTTP status and endpoint |

qBittorrent's HTTP statuses map to these codes as follows: 400 to
`invalid_argument`, 401 to `auth_failed`, 403 to `auth_failed` or `forbidden`
depending on whether credentials were accepted, 404 to `not_found`, 409 to
`conflict`, 415 to `invalid_argument` (not a valid torrent file), anything
else to `api_error`. qBittorrent's own 409 messages are often empty, so the
client adds the context (which name, which torrent) itself.

`confirmation_required` example, from `qbt-ai torrent delete --category old --delete-files`:

```json
{
  "error": {
    "code": "confirmation_required",
    "message": "torrent delete would remove 2 torrents and delete their files (5368709120 bytes)",
    "hint": "Show these targets to the user. Re-run with --yes to proceed, or with --dry-run to preview without an error.",
    "details": {
      "action": "torrent.delete",
      "delete_files": true,
      "count": 2,
      "total_size": 5368709120,
      "targets": [
        {"hash": "8c21...ce32", "name": "old-release-1", "size": 4294967296, "state": "stoppedUP", "category": "old", "content_path": "/downloads/old/old-release-1"},
        {"hash": "2aa4...aa05", "name": "old-release-2", "size": 1073741824, "state": "stalledUP", "category": "old", "content_path": "/downloads/old/old-release-2"}
      ]
    }
  }
}
```

`--dry-run` returns the same `targets` as a success document (`"dry_run":
true`, exit 0) and sends nothing to the server.

## 5. Selectors

Every command that targets torrents takes the same selectors:

| Selector | Meaning |
|---|---|
| `<hash>...` | One or more info hashes. Any unique prefix works. |
| `--filter STATE` | `downloading`, `seeding`, `completed`, `stopped`, `running`, `active`, `inactive`, `stalled`, `stalled_uploading`, `stalled_downloading`, `checking`, `moving`, `errored` |
| `--category NAME` | Torrents in the category. `--category ""` means uncategorized. |
| `--tag NAME` | Torrents with the tag. `--tag ""` means untagged. |
| `--name TEXT` | Case-insensitive substring of the torrent name |
| `--all` | Every torrent |

Rules:

- Selectors combine with AND. `--all` cannot be combined with the others.
- A targeting command with no selector fails with `invalid_argument`; it never
  falls back to "everything". (`torrent list` is the exception: no selector
  lists all.)
- A hash that matches nothing is `not_found`. A prefix that matches several is
  `ambiguous_selector`.
- A category or tag that does not exist is `not_found`, with the existing ones
  in the hint. This catches typos that would otherwise look like "0 torrents
  affected".
- A filter that legitimately matches nothing is a success with `"count": 0`.
- Commands that only make sense for one torrent (`torrent rename`, `torrent
  files ...`, `torrent trackers ...`) take a single `<hash>`.

## 6. Confirmation

| Needs `--yes` | Commands |
|---|---|
| Always | `torrent delete`; `app shutdown`, `app prefs set`, `app cookies set`, `app api-key rotate`, `app api-key delete`; `transfer limits set`, `transfer alt-speed set`, `transfer pause`, `transfer ban-peers`; `category remove`; `tag delete`; `rss remove`, `rss rule remove`, `rss rule import`; `search plugin uninstall`; `config remove` |
| When bulk (section 1, item 2) | Every other command that changes torrents: `start`, `stop`, `move`, `recheck`, `reannounce`, `set`, `queue`, `tag add/remove/set`, `peers add` |
| Never | Reads, and commands that only create something new (`torrent add`, `category create`, `tag create`, `rss feed add`, `rss rule set`, ...) |

Every command in the first two rows supports `--dry-run`.

## 7. Waiting

```
qbt-ai wait <sel> --until CONDITION [--timeout 600] [--interval 2] [--any]
```

| Condition | True when |
|---|---|
| `metadata` | The torrent has its metadata (a magnet has resolved) |
| `completed` | Download finished (`progress` is 1 and the state is an upload-side state) |
| `seeding` | Completed and not stopped |
| `stopped` | State is `stoppedDL` or `stoppedUP` |
| `removed` | The torrent is no longer in the list |
| `state:NAME` | The state equals a qBittorrent state name |

By default all selected torrents must satisfy the condition; `--any` returns
on the first. The command exits with `timeout` (11) when time runs out and
with `wait_failed` (12) as soon as a torrent enters `error` or
`missingFiles`, or disappears while a condition other than `removed` is
awaited. Both carry the last observed state in `details`, so the agent can
diagnose without another call. `--timeout 0` checks once and returns.

`search run` follows the same pattern for search jobs.

## 8. Configuration and credentials

Precedence, highest first: flags, `QBT_AI_*` environment variables, the
selected profile in the config file.

```toml
default_profile = "home"

[profiles.home]
url = "http://localhost:8080"
api_key = "qbt_..."

[profiles.seedbox]
url = "https://box.example.com/qbittorrent"
username = "admin"
password_file = "/run/secrets/qbt_password"
insecure = false
timeout = 30
```

- The API key is sent as `Authorization: Bearer <key>`. If both an API key and
  a username are configured, the API key wins.
- With a username and password the client logs in, runs the command, and logs
  out, all within one invocation. Nothing is cached on disk. The consequence
  for session-bound server state is described under "Changes agreed after
  approval" in section 1.
- Missing URL or credentials is a `config_error`. The tool never prompts.
- `config set` writes the file with mode `0600`. If an existing config file is
  readable by group or others, the tool warns on stderr.
- Credentials never appear on stdout, on stderr, or in `--verbose` logs.
  `config show` prints `"api_key": "<redacted>"`. `app prefs get` and `app
  cookies list` redact secret values (`web_ui_api_key`, proxy, mail, and DDNS
  passwords, cookie values) unless `--show-secrets` is passed.

## 9. Self-description

`qbt-ai schema` prints, with no network access:

```json
{
  "tool": "qbt-ai",
  "version": "0.1.0",
  "contract_version": 1,
  "conventions": ["Every command writes exactly one JSON object to stdout. ...", "..."],
  "global_flags": [...],
  "selectors": [...],
  "error_codes": [{"code": "not_found", "exit_code": 7, "description": "...", "action": "..."}],
  "error_schema": {"$ref": "#/definitions/ErrorDocument"},
  "commands": [
    {
      "path": "torrent delete",
      "summary": "Remove torrents, optionally with their files",
      "args": [],
      "flags": [{"name": "--delete-files", "type": "bool", "description": "..."}, {"name": "--yes", ...}, {"name": "--dry-run", ...}],
      "selectors": true,
      "mutating": true,
      "confirmation": "always",
      "min_version": "5.0.0",
      "endpoints": ["torrents/info", "torrents/delete"],
      "offline": false,
      "output": {"$ref": "#/definitions/TorrentAction"},
      "examples": ["qbt-ai torrent delete 8c2127 --dry-run"]
    }
  ],
  "definitions": {"TorrentAction": {...}, "Torrent": {...}}
}
```

`qbt-ai schema torrent delete` returns that one command plus the definitions
it references, which is what an agent needs before a single call.
`qbt-ai schema --summary` returns only paths and one-line summaries.

## 10. Implementation notes

These are internal choices; they are recorded here for the record, not for
approval.

- **HTTP client: written for this project**, on `net/http`, in
  `internal/qbt`. `autobrr/go-qbittorrent` is MIT-licensed and actively
  maintained, but it covers 95 of the 132 endpoints: the whole `search` scope
  is missing, as are API-key management, RSS rule import/export, the metadata
  endpoints, web-seed editing, and the 5.3 speed-limit endpoints. It also
  returns its own typed structs and wrapped errors, while this tool needs the
  raw HTTP status and body to build its error codes.
- **Dependencies** (all MIT-compatible): `spf13/cobra` and `spf13/pflag`
  (Apache-2.0, BSD-3) for the command tree, `BurntSushi/toml` (MIT) for the
  config file, `santhosh-tekuri/jsonschema` (Apache-2.0, tests only) for
  contract validation. Bencode and info-hash computation are about 150 lines
  and are written in-tree.
- **Layout:**

  ```
  cmd/qbt-ai/          main
  internal/cli/        commands, selectors, confirmation gate
  internal/qbt/        API client, one file per scope
  internal/model/      output types and the mapping from API responses
  internal/output/     JSON and --human rendering, error and exit codes
  internal/config/     flags, environment, profiles
  internal/schema/     schema generation
  internal/torrentfile/  bencode, info hash, test torrent builder
  schema/              committed JSON Schemas (the contract)
  test/integration/    tests against qbittorrent-nox in a container
  skill/qbt-ai/        SKILL.md and references/
  ```
- **Contract tests:** the output types generate the JSON Schemas. A test
  compares the generated schema document with the committed
  `schema/qbt-ai.schema.json` and fails on any difference, so neither a struct
  change nor a flag change can alter the contract silently. A second set
  validates each command's real output against the committed schema, and a
  third fails when a command has no such case.
- **Defaults chosen during implementation:** `torrent list` returns at most 50
  torrents unless `--limit` says otherwise (`total` always reports the real
  count), `torrent pieces` returns counts unless the per-piece arrays are
  asked for, and `wait` polls `torrents/info` for the selected hashes rather
  than `sync/maindata`.
- **Integration tests** run against `qbittorrentofficial/qbittorrent-nox` in a
  container (Docker or Podman, whichever is available), on 5.0, 5.1, 5.2, and
  5.3 in CI. Test torrents are generated by the tests from random
  bytes; a "completed" torrent is produced by placing its data in the save
  path before adding it, so no tracker or outside peer is involved. RSS and
  search tests use a feed and a search plugin served by the test itself.
