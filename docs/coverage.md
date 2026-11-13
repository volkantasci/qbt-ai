# API coverage

Every WebUI API endpoint of qBittorrent 5.3.0 (WebAPI 2.16.2) and the `qbt-ai`
command that covers it.

The endpoint list was extracted from the qBittorrent source
(`src/webui/api/*controller.h` and the method table in
`src/webui/webapplication.h`) at the tags `release-5.0.0`, `release-5.1.0`,
`release-5.2.0`, and `release-5.3.0`, not from the wiki, which lags behind.

| qBittorrent | WebAPI | Endpoints |
|---|---|---|
| 5.0.0 | 2.11.2 | 106 |
| 5.1.0 | 2.11.4 | 112 |
| 5.2.0 | 2.15.1 | 123 |
| 5.3.0 | 2.16.2 | 132 |

**Status** is one of:

- `planned`: designed, not implemented yet
- `done`: implemented and covered by tests
- `internal`: used by the client itself, deliberately not exposed as a command
- `out of scope`: deliberately not covered; the note says why

**Since** is the first qBittorrent 5.x release that has the endpoint. A command
that needs an endpoint the server does not have fails with the `unsupported`
error code and names the required version.


## Application (`app/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `app/buildInfo` | 5.0 | `app info` | planned |  |
| `app/cookies` | 5.1 | `app cookies list` | planned | cookie values redacted unless `--show-secrets` |
| `app/defaultSavePath` | 5.0 | `app info` | planned |  |
| `app/deleteAPIKey` | 5.2 | `app api-key delete` | planned | always needs `--yes` |
| `app/getDirectoryContent` | 5.0 | `app ls` | planned |  |
| `app/getFreeSpaceAtPath` | 5.3 | `app free-space` | planned |  |
| `app/networkInterfaceAddressList` | 5.0 | `app interfaces --addresses <iface>` | planned |  |
| `app/networkInterfaceList` | 5.0 | `app interfaces` | planned |  |
| `app/preferences` | 5.0 | `app prefs get` | planned | secret values redacted unless `--show-secrets` |
| `app/processInfo` | 5.2 | `app info` | planned |  |
| `app/rotateAPIKey` | 5.2 | `app api-key rotate` | planned | new key is written to the profile (`--save`) or printed only with `--reveal` |
| `app/sendTestEmail` | 5.0 | `app test-email` | planned |  |
| `app/setCookies` | 5.1 | `app cookies set` | planned | always needs `--yes` |
| `app/setPreferences` | 5.0 | `app prefs set` | planned | always needs `--yes`; dry-run shows old/new diff |
| `app/shutdown` | 5.0 | `app shutdown` | planned | always needs `--yes` |
| `app/version` | 5.0 | `status`, `app info` | planned |  |
| `app/webapiVersion` | 5.0 | `status`, `app info` | planned |  |

## Authentication (`auth/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `auth/login` | 5.0 | (internal) | internal | called by the client at the start of each invocation of a username/password profile |
| `auth/logout` | 5.0 | (internal) | internal | called by the client at the end of each invocation of a username/password profile |

## Transfer (`transfer/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `transfer/banPeers` | 5.0 | `transfer ban-peers` | planned | always needs `--yes` |
| `transfer/downloadLimit` | 5.0 | `transfer limits get` | planned |  |
| `transfer/getSpeedLimits` | 5.3 | `transfer limits get` | planned | on <5.3 the same data is read from the per-direction endpoints and preferences |
| `transfer/info` | 5.0 | `status`, `transfer info` | planned |  |
| `transfer/pauseSession` | 5.3 | `transfer pause` | planned | needs `--yes` |
| `transfer/resumeSession` | 5.3 | `transfer resume` | planned |  |
| `transfer/setDownloadLimit` | 5.0 | `transfer limits set --down` | planned | needs `--yes` (setting change) |
| `transfer/setSpeedLimits` | 5.3 | `transfer limits set` | planned | on <5.3 emulated with the per-direction endpoints and preferences |
| `transfer/setSpeedLimitsMode` | 5.0 | `transfer alt-speed set on|off` | planned | needs `--yes` (setting change) |
| `transfer/setUploadLimit` | 5.0 | `transfer limits set --up` | planned | needs `--yes` (setting change) |
| `transfer/speedLimitsMode` | 5.0 | `transfer alt-speed get` | planned |  |
| `transfer/toggleSpeedLimitsMode` | 5.0 | (not used) | out of scope | a toggle is not idempotent; `transfer alt-speed set on|off` uses `setSpeedLimitsMode` instead |
| `transfer/uploadLimit` | 5.0 | `transfer limits get` | planned |  |

## Torrents (`torrents/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `torrents/add` | 5.0 | `torrent add` | planned | magnet, URL, and .torrent file sources; returns the hashes it added |
| `torrents/addPeers` | 5.0 | `torrent peers add` | planned |  |
| `torrents/addTags` | 5.0 | `torrent tag add` | planned |  |
| `torrents/addTrackers` | 5.0 | `torrent trackers add` | planned |  |
| `torrents/addWebSeeds` | 5.1 | `torrent webseeds add` | planned |  |
| `torrents/bottomPrio` | 5.0 | `torrent queue bottom` | planned |  |
| `torrents/categories` | 5.0 | `category list` | planned |  |
| `torrents/count` | 5.0 | `torrent count` | planned |  |
| `torrents/createCategory` | 5.0 | `category create` | planned |  |
| `torrents/createTags` | 5.0 | `tag create` | planned |  |
| `torrents/decreasePrio` | 5.0 | `torrent queue down` | planned |  |
| `torrents/delete` | 5.0 | `torrent delete` | planned | always needs `--yes` |
| `torrents/deleteTags` | 5.0 | `tag delete` | planned | always needs `--yes` |
| `torrents/downloadFile` | 5.3 | `torrent files download` | planned | writes file content to `--output`, never to stdout |
| `torrents/downloadLimit` | 5.0 | `torrent list`, `torrent show` | planned | `dl_limit` field; the dedicated endpoint adds nothing |
| `torrents/editCategory` | 5.0 | `category edit` | planned |  |
| `torrents/editTracker` | 5.0 | `torrent trackers edit` | planned |  |
| `torrents/editWebSeed` | 5.1 | `torrent webseeds edit` | planned |  |
| `torrents/export` | 5.0 | `torrent export` | planned | writes the .torrent to `--output` |
| `torrents/fetchMetadata` | 5.2 | `torrent metadata fetch` | planned |  |
| `torrents/filePrio` | 5.0 | `torrent files set-priority` | planned |  |
| `torrents/files` | 5.0 | `torrent files list` | planned |  |
| `torrents/increasePrio` | 5.0 | `torrent queue up` | planned |  |
| `torrents/info` | 5.0 | `torrent list`, `torrent show` | planned | also resolves selectors for every targeting command |
| `torrents/parseMetadata` | 5.2 | `torrent metadata parse` | planned |  |
| `torrents/pieceAvailability` | 5.2 | `torrent pieces --availability` | planned |  |
| `torrents/pieceHashes` | 5.0 | `torrent pieces --hashes` | planned |  |
| `torrents/pieceStates` | 5.0 | `torrent pieces` | planned |  |
| `torrents/properties` | 5.0 | `torrent show` | planned | merged with the `torrents/info` record |
| `torrents/reannounce` | 5.0 | `torrent reannounce` | planned |  |
| `torrents/recheck` | 5.0 | `torrent recheck` | planned |  |
| `torrents/removeCategories` | 5.0 | `category remove` | planned | always needs `--yes` |
| `torrents/removeTags` | 5.0 | `torrent tag remove` | planned |  |
| `torrents/removeTrackers` | 5.0 | `torrent trackers remove` | planned |  |
| `torrents/removeWebSeeds` | 5.1 | `torrent webseeds remove` | planned |  |
| `torrents/rename` | 5.0 | `torrent rename` | planned |  |
| `torrents/renameFile` | 5.0 | `torrent files rename` | planned |  |
| `torrents/renameFolder` | 5.0 | `torrent files rename --folder` | planned |  |
| `torrents/saveMetadata` | 5.2 | `torrent metadata save` | planned | writes the .torrent to `--output` |
| `torrents/setAutoManagement` | 5.0 | `torrent set --auto-tmm` | planned |  |
| `torrents/setCategory` | 5.0 | `torrent set --category` | planned |  |
| `torrents/setComment` | 5.2 | `torrent set --comment` | planned |  |
| `torrents/setDownloadLimit` | 5.0 | `torrent set --dl-limit` | planned |  |
| `torrents/setDownloadPath` | 5.0 | `torrent set --download-path` | planned |  |
| `torrents/setForceStart` | 5.0 | `torrent set --force-start` | planned |  |
| `torrents/setLocation` | 5.0 | `torrent move` | planned |  |
| `torrents/setSavePath` | 5.0 | `torrent set --save-path` | planned |  |
| `torrents/setShareLimits` | 5.0 | `torrent set --ratio-limit/--seeding-time-limit/--inactive-seeding-time-limit/--share-limit-action` | planned |  |
| `torrents/setSSLParameters` | 5.0 | `torrent ssl set` | planned | low priority |
| `torrents/setSuperSeeding` | 5.0 | `torrent set --super-seeding` | planned |  |
| `torrents/setTags` | 5.1 | `torrent tag set` | planned | emulated with add/remove on 5.0 |
| `torrents/setUploadLimit` | 5.0 | `torrent set --up-limit` | planned |  |
| `torrents/SSLParameters` | 5.0 | `torrent ssl get` | planned | low priority |
| `torrents/start` | 5.0 | `torrent start` | planned |  |
| `torrents/stop` | 5.0 | `torrent stop` | planned |  |
| `torrents/tags` | 5.0 | `tag list` | planned |  |
| `torrents/toggleFirstLastPiecePrio` | 5.0 | `torrent set --first-last-piece` | planned | made idempotent, same as above |
| `torrents/toggleSequentialDownload` | 5.0 | `torrent set --sequential` | planned | made idempotent: only torrents whose current value differs are toggled |
| `torrents/topPrio` | 5.0 | `torrent queue top` | planned |  |
| `torrents/trackers` | 5.0 | `torrent trackers list` | planned |  |
| `torrents/uploadLimit` | 5.0 | `torrent list`, `torrent show` | planned | `up_limit` field; the dedicated endpoint adds nothing |
| `torrents/webseeds` | 5.0 | `torrent webseeds list` | planned |  |

## Sync (`sync/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `sync/maindata` | 5.0 | `sync maindata` | planned | also the data source for `wait` |
| `sync/torrentPeers` | 5.0 | `torrent peers`, `sync peers` | planned |  |

## Log (`log/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `log/main` | 5.0 | `log main` | planned |  |
| `log/peers` | 5.0 | `log peers` | planned |  |

## RSS (`rss/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `rss/addFeed` | 5.0 | `rss feed add` | planned |  |
| `rss/addFolder` | 5.0 | `rss folder add` | planned |  |
| `rss/cloneRule` | 5.3 | `rss rule clone` | planned |  |
| `rss/exportRules` | 5.3 | `rss rule export` | planned |  |
| `rss/importRules` | 5.3 | `rss rule import` | planned | always needs `--yes` |
| `rss/items` | 5.0 | `rss list` | planned |  |
| `rss/markAsRead` | 5.0 | `rss mark-read` | planned |  |
| `rss/matchingArticles` | 5.0 | `rss rule matches` | planned |  |
| `rss/moveItem` | 5.0 | `rss move` | planned |  |
| `rss/refreshItem` | 5.0 | `rss refresh` | planned |  |
| `rss/removeItem` | 5.0 | `rss remove` | planned | always needs `--yes` |
| `rss/removeRule` | 5.0 | `rss rule remove` | planned | always needs `--yes` |
| `rss/renameRule` | 5.0 | `rss rule rename` | planned |  |
| `rss/rules` | 5.0 | `rss rule list` | planned |  |
| `rss/setFeedRefreshInterval` | 5.2 | `rss feed set-interval` | planned |  |
| `rss/setFeedURL` | 5.0 | `rss feed set-url` | planned |  |
| `rss/setRule` | 5.0 | `rss rule set` | planned |  |

## Search (`search/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `search/delete` | 5.0 | `search delete` | planned |  |
| `search/downloadTorrent` | 5.0 | `search download` | planned |  |
| `search/enablePlugin` | 5.0 | `search plugin enable`, `search plugin disable` | planned |  |
| `search/installPlugin` | 5.0 | `search plugin install` | planned |  |
| `search/plugins` | 5.0 | `search plugin list` | planned |  |
| `search/results` | 5.0 | `search run`, `search results` | planned |  |
| `search/start` | 5.0 | `search run`, `search start` | planned | `run` = start + wait + results + delete in one call |
| `search/status` | 5.0 | `search status` | planned |  |
| `search/stop` | 5.0 | `search stop` | planned |  |
| `search/uninstallPlugin` | 5.0 | `search plugin uninstall` | planned | always needs `--yes` |
| `search/updatePlugins` | 5.0 | `search plugin update` | planned |  |

## Torrent creator (`torrentcreator/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `torrentcreator/addTask` | 5.0 | `creator add` | planned |  |
| `torrentcreator/deleteTask` | 5.0 | `creator delete` | planned |  |
| `torrentcreator/status` | 5.0 | `creator status` | planned |  |
| `torrentcreator/torrentFile` | 5.0 | `creator download` | planned | writes the .torrent to `--output` |

## Client data (`clientdata/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `clientdata/load` | 5.2 | `app clientdata get` | planned | low priority: WebUI-private key/value store |
| `clientdata/store` | 5.2 | `app clientdata set` | planned | low priority: WebUI-private key/value store |

## Summary

| Status | Endpoints |
|---|---|
| internal | 2 |
| out of scope | 1 |
| planned | 129 |
| **total** | **132** |

## Commands with no endpoint of their own

| Command | What it does |
|---|---|
| `schema` | Prints the command tree, flags, output schemas, and error codes as JSON. No network access. |
| `version` | Prints the tool version. No network access. |
| `status` | Health check: reachability, authentication, versions, connection status, transfer totals. |
| `wait` | Polls `sync/maindata` until the selected torrents reach a condition or the timeout expires. |
| `config show`, `config path`, `config set`, `config remove`, `config use` | Manage profiles in the configuration file. No network access. |
