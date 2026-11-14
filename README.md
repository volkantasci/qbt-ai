# qbt-ai

An agent-first command-line client for [qBittorrent](https://www.qbittorrent.org/)
5.x, and a skill that teaches AI agents to use it.

qBittorrent already has good command-line clients. They are built for people:
tables on stdout, free-text errors, the occasional prompt. `qbt-ai` exists
because its primary user is a language model. Every design decision answers
one question: can an agent that reads the output pick its next step without
running another command or guessing?

```console
$ qbt-ai torrent add "magnet:?xt=urn:btih:8c212779b4abde7c6bc608063a0d008b7e40ce32" --category linux
{"action":"torrent.add","dry_run":false,"count":1,"hashes":["8c212779b4abde7c6bc608063a0d008b7e40ce32"],...}

$ qbt-ai wait 8c2127 --until completed --timeout 3600
{"condition":"completed","reached":true,"elapsed_seconds":1284,"torrents":[{"hash":"8c21...","state":"stalledUP","progress":1,"content_path":"/downloads/linux/debian-13.1.0-amd64-netinst.iso",...}]}

$ qbt-ai torrent delete --category old --delete-files
{"error":{"code":"confirmation_required","message":"torrent delete would remove 2 torrent(s) and permanently delete their files (5368709120 bytes)","hint":"Nothing was changed. Show details to the user, then re-run the same command with --yes ...","details":{"targets":[...]}}}
$ echo $?
10
```

## What makes it agent-first

- **One JSON document per command.** stdout always holds exactly one JSON
  object; logs and warnings go to stderr. `--human` prints tables for people.
- **Units an agent does not have to parse.** Sizes are bytes, speeds are bytes
  per second, durations are seconds (`*_seconds`), times are RFC 3339 UTC
  (`*_at`). qBittorrent's sentinel numbers (`-1`, `-2`, `8640000`) never
  appear: unknown, not applicable, and unlimited are `null`.
- **Errors are data.** A failure is `{"error": {"code", "message", "hint",
  "details"}}` with a stable `code` from a closed set and a matching exit
  code. The `hint` names the next sensible step.
- **Never interactive.** No prompts, no pager. Missing information is an error
  that says what is missing.
- **Destructive commands need `--yes`.** Without it they change nothing and
  return `confirmation_required` with the list of what would be affected.
  Every command that changes something supports `--dry-run`.
- **The same selectors everywhere.** Hash prefixes, `--filter`, `--category`,
  `--tag`, `--name`, `--all`, on every command that targets torrents.
- **Self-describing.** `qbt-ai schema` prints the command tree, flags, output
  schemas, and error codes as JSON, so an agent can learn the interface from
  the binary it has.
- **Waiting is a command.** `qbt-ai wait` blocks until torrents reach a
  condition and fails fast, with a reason, when they cannot.
- **It checks what the API lets slide.** Unknown preference keys, RSS paths,
  rule names, and tracker URLs are silently ignored by qBittorrent; `qbt-ai`
  reports them as `not_found` with the valid values.

## Install

```sh
go install github.com/volkantasci/qbt-ai/cmd/qbt-ai@latest
```

Or download a binary for Linux, macOS, or Windows from the
[releases](https://github.com/volkantasci/qbt-ai/releases).

Requires qBittorrent 5.0 or later (`qbittorrent-nox` included) with the WebUI
enabled.

## Connect

Use an API key where you can (qBittorrent 5.2+, Options > WebUI). Keep the
secret in a file or the environment rather than on the command line:

```sh
qbt-ai config set home --url http://localhost:8080 --api-key-file ~/.config/qbt-ai/home.key
qbt-ai status
```

Settings are resolved in this order: flags, `QBT_AI_*` environment variables,
then the selected profile in `~/.config/qbt-ai/config.toml`.

| Flag | Environment | |
|---|---|---|
| `--profile` | `QBT_AI_PROFILE` | Profile from the config file |
| `--url` | `QBT_AI_URL` | WebUI address |
| `--api-key`, `--api-key-file` | `QBT_AI_API_KEY`, `QBT_AI_API_KEY_FILE` | API key (preferred) |
| `--username` | `QBT_AI_USERNAME` | Username for password login |
| `--password`, `--password-file` | `QBT_AI_PASSWORD`, `QBT_AI_PASSWORD_FILE` | Password |
| `--timeout` | `QBT_AI_TIMEOUT` | Per-request timeout in seconds (default 30) |
| `--insecure` | `QBT_AI_INSECURE` | Skip TLS certificate verification |
| `--config` | `QBT_AI_CONFIG` | Config file location |

Credentials never appear in output or logs. `config show` redacts them, as do
`app prefs get`, `app cookies list`, and `torrent ssl get` for the secrets
qBittorrent itself stores.

With password login, `qbt-ai` logs in and out within each invocation and keeps
nothing on disk. Two things in qBittorrent are tied to the login session, so
they need an API key: deltas from `sync maindata --rid`, and, before 5.3,
search jobs managed step by step (`search run` works everywhere).

## Commands

```
qbt-ai
├── schema [command...]     the interface as JSON
├── status                  reachable? authenticated? what is it doing?
├── wait <sel> --until ...  block until torrents reach a condition
├── config                  show | path | set | remove | use
├── torrent                 list | count | show | add | start | stop | delete | move |
│                           recheck | reannounce | rename | set | export |
│                           queue | tag | files | trackers | webseeds | peers |
│                           pieces | metadata | ssl
├── category, tag           list | create | edit | remove / delete
├── transfer                info | limits | alt-speed | pause | resume | ban-peers
├── app                     info | prefs | cookies | api-key | interfaces | ls |
│                           free-space | test-email | clientdata | shutdown
├── rss                     list | feed | folder | move | remove | refresh | mark-read | rule
├── search                  run | start | status | results | stop | delete | download | plugin
├── log                     main | peers
├── sync                    maindata | peers
└── creator                 add | status | download | delete
```

116 commands cover 127 of the 132 endpoints of the qBittorrent 5.3 WebUI API;
[docs/coverage.md](docs/coverage.md) maps each endpoint to its command and
explains the five that are not exposed. The reference for every command is the
tool itself:

```sh
qbt-ai schema --summary        # every command with a one-line summary
qbt-ai schema torrent add      # arguments, flags, output schema, examples
qbt-ai schema torrent add --brief   # the same without the output definitions
```

## Search

Search runs through qBittorrent's own search plugins, which a fresh
`qbittorrent-nox` does not have. Install some from qBittorrent's plugin
repository by name, then search in one call:

```sh
qbt-ai search plugin install --official piratebay limetorrents
qbt-ai search run "debian 13 netinst" --limit 10
```

`--official jackett` installs the plugin for [Jackett](https://github.com/Jackett/Jackett),
which searches every indexer configured there, private trackers included;
[the skill's notes on search sources](skill/qbt-ai/references/search-sources.md)
describe the setup. `search plugin install` waits until qBittorrent has
actually loaded each plugin, because qBittorrent reports nothing when an
installation fails.

## Error codes

| Exit | `error.code` | When |
|---|---|---|
| 0 | | Success |
| 1 | `internal` | A bug in `qbt-ai` |
| 2 | `invalid_argument` | Unknown flag, bad value, missing argument, no selector |
| 3 | `config_error` | No URL, no credentials, unreadable config, unknown profile |
| 4 | `unreachable` | DNS, connection refused, TLS failure, request timeout |
| 5 | `auth_failed` | Wrong API key or password |
| 6 | `forbidden` | Address banned, or the server refused a path |
| 7 | `not_found` | Hash, category, tag, rule, feed, job, or path does not exist |
| 8 | `ambiguous_selector` | A hash prefix matches more than one torrent |
| 9 | `conflict` | Name taken, already present, or wrong state for the operation |
| 10 | `confirmation_required` | A destructive, bulk, or settings command ran without `--yes` |
| 11 | `timeout` | `wait` or `search run` ran out of time |
| 12 | `wait_failed` | A waited-on torrent can no longer reach the condition |
| 13 | `unsupported` | The server is too old for the command |
| 14 | `api_error` | qBittorrent answered with something unexpected |

Codes and exit statuses are part of the contract and do not change.

## The skill

[`skill/qbt-ai/`](skill/qbt-ai/) is an [Agent Skill](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview):
a `SKILL.md` that teaches an agent that has never seen the tool how to check
the connection, read the output, act on each error code, and carry out the
common jobs (add and wait, diagnose a stuck torrent, free disk space, set up
RSS automation, organize with categories and tags), plus the safety rules for
anything destructive. It deliberately does not copy the command reference; it
sends the agent to `qbt-ai schema`.

To use it with Claude Code, copy the directory into a skills location:

```sh
cp -r skill/qbt-ai ~/.claude/skills/
```

## The output contract

The JSON Schemas of every command's output live in
[`schema/qbt-ai.schema.json`](schema/qbt-ai.schema.json) and are what
`qbt-ai schema` serves. They are generated from the Go types in
`internal/model`, and the tests hold the line in three ways:

- the generated schema must equal the committed file, so a renamed field or a
  changed flag fails until the file is regenerated on purpose;
- every command has at least one test that validates its real output against
  the committed schema (`additionalProperties: false`, so stray fields fail);
- the integration suite repeats that validation against a real server.

Within a contract version (`contract_version` in `qbt-ai schema`), fields are
never renamed or removed and never change type. New fields may be added.

## Why its own HTTP client

`qbt-ai` talks to qBittorrent through a small client written for this project
(`internal/qbt`, standard library only). The obvious alternative,
[autobrr/go-qbittorrent](https://github.com/autobrr/go-qbittorrent), is
MIT-licensed and actively maintained, but as of November 2026 it covers 95
of the 132 endpoints: the whole `search` scope is missing, as are API-key
management, RSS rule import and export, the metadata endpoints, web-seed
editing, and the 5.3 speed-limit endpoints. It also returns its own typed
structs and wrapped errors, while this tool needs the raw HTTP status and body
of each response to build its error codes and hints. Endpoint lists were taken
from the qBittorrent source (`src/webui/api`) at each 5.x release tag rather
than from the wiki, which lags behind.

Dependencies are [cobra](https://github.com/spf13/cobra) (Apache-2.0),
[BurntSushi/toml](https://github.com/BurntSushi/toml) (MIT), and, for tests
only, [santhosh-tekuri/jsonschema](https://github.com/santhosh-tekuri/jsonschema)
(Apache-2.0).

## Development

```sh
go test ./...                                         # unit and contract tests, no server needed
go test -tags integration ./test/integration          # against qbittorrent-nox in Docker or Podman
QBT_AI_TEST_IMAGE=docker.io/qbittorrentofficial/qbittorrent-nox:5.0.5-1 \
  go test -tags integration ./test/integration        # another server version
go test ./internal/cli -run 'TestSchemaGolden|TestCoverageDocument' -update   # after an intended interface change
```

The integration suite builds the binary and runs it against a real
`qbittorrent-nox` container. It needs no outside network: torrents are
generated from random bytes, a finished download is produced by placing the
data before adding the torrent, and RSS feeds and a search plugin are served
from inside the container. It fails if any command was never run successfully
against the server. CI runs it on qBittorrent 5.0, 5.1, 5.2, and 5.3.

Design notes are in [docs/design.md](docs/design.md).

## License

[MIT](LICENSE). qBittorrent itself is licensed under the GPL; `qbt-ai` only
talks to it over HTTP and contains none of its code.
