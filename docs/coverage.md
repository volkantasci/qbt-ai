# API coverage

Every WebUI API endpoint of qBittorrent 5.3.0 (WebAPI 2.16.2) and the `qbt-ai`
command that covers it.

This file is generated from the command definitions and checked by the tests:
regenerate it with `go test ./internal/cli -run TestCoverageDocument -update`.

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

- `done`: implemented, unit tested, and run against a real qbittorrent-nox
- `internal`: used by the client itself, deliberately not exposed as a command
- `covered by a field`: the same data is part of another command's output
- `out of scope`: deliberately not covered; the note says why

**Since** is the first qBittorrent 5.x release that has the endpoint. A command
that needs an endpoint the server does not have fails with the `unsupported`
error code and names the required version.

## Application (`app/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `app/buildInfo` | 5.0 | `app info` | done |  |
| `app/cookies` | 5.1 | `app cookies list` | done | Cookie values are redacted unless `--show-secrets` is given. |
| `app/defaultSavePath` | 5.0 | `app info` | done |  |
| `app/deleteAPIKey` | 5.2 | `app api-key delete` | done |  |
| `app/getDirectoryContent` | 5.0 | `app ls` | done |  |
| `app/getFreeSpaceAtPath` | 5.3 | `app free-space` | done |  |
| `app/networkInterfaceAddressList` | 5.0 | `app interfaces` | done |  |
| `app/networkInterfaceList` | 5.0 | `app interfaces` | done |  |
| `app/preferences` | 5.0 | `app prefs get` | done | Secret values are redacted unless `--show-secrets` is given. |
| `app/processInfo` | 5.2 | `app info` | done |  |
| `app/rotateAPIKey` | 5.2 | `app api-key rotate` | done | The new key is saved to the profile (`--save`) or printed only with `--reveal`. |
| `app/sendTestEmail` | 5.0 | `app test-email` | done |  |
| `app/setCookies` | 5.1 | `app cookies set` | done |  |
| `app/setPreferences` | 5.0 | `app prefs set` | done |  |
| `app/shutdown` | 5.0 | `app shutdown` | done |  |
| `app/version` | 5.0 | `status`, `app info` | done |  |
| `app/webapiVersion` | 5.0 | `status`, `app info` | done |  |

## Authentication (`auth/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `auth/login` | 5.0 | (none) | internal | Called by the client at the start of each invocation of a username/password profile. |
| `auth/logout` | 5.0 | (none) | internal | Called by the client at the end of each invocation of a username/password profile. |

## Transfer (`transfer/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `transfer/banPeers` | 5.0 | `transfer ban-peers` | done |  |
| `transfer/downloadLimit` | 5.0 | `transfer limits get`, `transfer limits set` | done |  |
| `transfer/getSpeedLimits` | 5.3 | `transfer limits get`, `transfer limits set` | done | Before 5.3 the same data comes from the per-direction endpoints and the preferences. |
| `transfer/info` | 5.0 | `transfer info` | done |  |
| `transfer/pauseSession` | 5.3 | `transfer pause` | done |  |
| `transfer/resumeSession` | 5.3 | `transfer resume` | done |  |
| `transfer/setDownloadLimit` | 5.0 | `transfer limits set` | done |  |
| `transfer/setSpeedLimits` | 5.3 | `transfer limits set` | done | Before 5.3 the per-direction endpoints and the preferences are used. |
| `transfer/setSpeedLimitsMode` | 5.0 | `transfer alt-speed set` | done |  |
| `transfer/setUploadLimit` | 5.0 | `transfer limits set` | done |  |
| `transfer/speedLimitsMode` | 5.0 | `transfer alt-speed get` | done |  |
| `transfer/toggleSpeedLimitsMode` | 5.0 | (none) | out of scope | A toggle is not idempotent. `transfer alt-speed set on|off` uses `transfer/setSpeedLimitsMode` instead. |
| `transfer/uploadLimit` | 5.0 | `transfer limits get`, `transfer limits set` | done |  |

## Torrents (`torrents/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `torrents/add` | 5.0 | `torrent add` | done | Always returns the hashes it added. |
| `torrents/addPeers` | 5.0 | `torrent peers add` | done |  |
| `torrents/addTags` | 5.0 | `torrent tag add`, `torrent tag remove`, `torrent tag set` | done |  |
| `torrents/addTrackers` | 5.0 | `torrent trackers add` | done |  |
| `torrents/addWebSeeds` | 5.1 | `torrent webseeds add` | done |  |
| `torrents/bottomPrio` | 5.0 | `torrent queue bottom` | done |  |
| `torrents/categories` | 5.0 | `category list` | done |  |
| `torrents/count` | 5.0 | `torrent count` | done |  |
| `torrents/createCategory` | 5.0 | `category create` | done |  |
| `torrents/createTags` | 5.0 | `tag create` | done |  |
| `torrents/decreasePrio` | 5.0 | `torrent queue down` | done |  |
| `torrents/delete` | 5.0 | `torrent delete` | done |  |
| `torrents/deleteTags` | 5.0 | `tag delete` | done |  |
| `torrents/downloadFile` | 5.3 | `torrent files download` | done |  |
| `torrents/downloadLimit` | 5.0 | (none) | covered by a field | The `dl_limit` field of `torrent list` and `torrent show` carries the same value. |
| `torrents/editCategory` | 5.0 | `category edit` | done |  |
| `torrents/editTracker` | 5.0 | `torrent trackers edit` | done |  |
| `torrents/editWebSeed` | 5.1 | `torrent webseeds edit` | done |  |
| `torrents/export` | 5.0 | `torrent export` | done |  |
| `torrents/fetchMetadata` | 5.2 | `torrent metadata fetch` | done |  |
| `torrents/filePrio` | 5.0 | `torrent files set-priority` | done |  |
| `torrents/files` | 5.0 | `torrent files list` | done |  |
| `torrents/increasePrio` | 5.0 | `torrent queue up` | done |  |
| `torrents/info` | 5.0 | `torrent list`, `torrent show`, `torrent count` | done | Also resolves the selectors of every targeting command, and is what `wait` polls. |
| `torrents/parseMetadata` | 5.2 | `torrent metadata parse` | done |  |
| `torrents/pieceAvailability` | 5.2 | `torrent pieces` | done |  |
| `torrents/pieceHashes` | 5.0 | `torrent pieces` | done |  |
| `torrents/pieceStates` | 5.0 | `torrent pieces` | done |  |
| `torrents/properties` | 5.0 | `torrent show` | done |  |
| `torrents/reannounce` | 5.0 | `torrent reannounce` | done |  |
| `torrents/recheck` | 5.0 | `torrent recheck` | done |  |
| `torrents/removeCategories` | 5.0 | `category remove` | done |  |
| `torrents/removeTags` | 5.0 | `torrent tag add`, `torrent tag remove`, `torrent tag set` | done |  |
| `torrents/removeTrackers` | 5.0 | `torrent trackers remove` | done |  |
| `torrents/removeWebSeeds` | 5.1 | `torrent webseeds remove` | done |  |
| `torrents/rename` | 5.0 | `torrent rename` | done |  |
| `torrents/renameFile` | 5.0 | `torrent files rename` | done |  |
| `torrents/renameFolder` | 5.0 | `torrent files rename` | done |  |
| `torrents/saveMetadata` | 5.2 | `torrent metadata save` | done |  |
| `torrents/setAutoManagement` | 5.0 | `torrent set` | done |  |
| `torrents/setCategory` | 5.0 | `torrent set` | done |  |
| `torrents/setComment` | 5.2 | `torrent set` | done |  |
| `torrents/setDownloadLimit` | 5.0 | `torrent set` | done |  |
| `torrents/setDownloadPath` | 5.0 | `torrent set` | done |  |
| `torrents/setForceStart` | 5.0 | `torrent set` | done |  |
| `torrents/setLocation` | 5.0 | `torrent move` | done |  |
| `torrents/setSavePath` | 5.0 | `torrent set` | done |  |
| `torrents/setShareLimits` | 5.0 | `torrent set` | done |  |
| `torrents/setSSLParameters` | 5.0 | `torrent ssl set` | done |  |
| `torrents/setSuperSeeding` | 5.0 | `torrent set` | done |  |
| `torrents/setTags` | 5.1 | `torrent tag add`, `torrent tag remove`, `torrent tag set` | done | Emulated with removeTags and addTags on 5.0. |
| `torrents/setUploadLimit` | 5.0 | `torrent set` | done |  |
| `torrents/SSLParameters` | 5.0 | `torrent ssl get` | done |  |
| `torrents/start` | 5.0 | `torrent start` | done |  |
| `torrents/stop` | 5.0 | `torrent stop` | done |  |
| `torrents/tags` | 5.0 | `tag list` | done |  |
| `torrents/toggleFirstLastPiecePrio` | 5.0 | `torrent set` | done | Made idempotent: only torrents whose value differs are toggled. |
| `torrents/toggleSequentialDownload` | 5.0 | `torrent set` | done | Made idempotent: only torrents whose value differs are toggled. |
| `torrents/topPrio` | 5.0 | `torrent queue top` | done |  |
| `torrents/trackers` | 5.0 | `torrent trackers list`, `torrent show` | done |  |
| `torrents/uploadLimit` | 5.0 | (none) | covered by a field | The `up_limit` field of `torrent list` and `torrent show` carries the same value. |
| `torrents/webseeds` | 5.0 | `torrent webseeds list` | done |  |

## Sync (`sync/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `sync/maindata` | 5.0 | `sync maindata`, `status` | done | Deltas need API-key authentication; see `sync maindata`. |
| `sync/torrentPeers` | 5.0 | `torrent peers list`, `sync peers` | done |  |

## Log (`log/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `log/main` | 5.0 | `log main` | done |  |
| `log/peers` | 5.0 | `log peers` | done |  |

## RSS (`rss/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `rss/addFeed` | 5.0 | `rss feed add` | done |  |
| `rss/addFolder` | 5.0 | `rss folder add` | done |  |
| `rss/cloneRule` | 5.3 | `rss rule clone` | done |  |
| `rss/exportRules` | 5.3 | `rss rule export` | done |  |
| `rss/importRules` | 5.3 | `rss rule import` | done |  |
| `rss/items` | 5.0 | `rss list` | done |  |
| `rss/markAsRead` | 5.0 | `rss mark-read` | done |  |
| `rss/matchingArticles` | 5.0 | `rss rule matches` | done |  |
| `rss/moveItem` | 5.0 | `rss move` | done |  |
| `rss/refreshItem` | 5.0 | `rss refresh` | done |  |
| `rss/removeItem` | 5.0 | `rss remove` | done |  |
| `rss/removeRule` | 5.0 | `rss rule remove` | done |  |
| `rss/renameRule` | 5.0 | `rss rule rename` | done |  |
| `rss/rules` | 5.0 | `rss rule list` | done |  |
| `rss/setFeedRefreshInterval` | 5.2 | `rss feed set-interval` | done |  |
| `rss/setFeedURL` | 5.0 | `rss feed set-url` | done |  |
| `rss/setRule` | 5.0 | `rss rule set` | done |  |

## Search (`search/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `search/delete` | 5.0 | `search delete`, `search run` | done |  |
| `search/downloadTorrent` | 5.0 | `search download` | done |  |
| `search/enablePlugin` | 5.0 | `search plugin disable`, `search plugin enable` | done |  |
| `search/installPlugin` | 5.0 | `search plugin install` | done |  |
| `search/plugins` | 5.0 | `search plugin list` | done |  |
| `search/results` | 5.0 | `search run`, `search results` | done |  |
| `search/start` | 5.0 | `search run`, `search start` | done | `search run` starts, waits, returns the results, and deletes the job. |
| `search/status` | 5.0 | `search status` | done |  |
| `search/stop` | 5.0 | `search stop`, `search run` | done |  |
| `search/uninstallPlugin` | 5.0 | `search plugin uninstall` | done |  |
| `search/updatePlugins` | 5.0 | `search plugin update` | done |  |

## Torrent creator (`torrentcreator/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `torrentcreator/addTask` | 5.0 | `creator add` | done |  |
| `torrentcreator/deleteTask` | 5.0 | `creator delete` | done |  |
| `torrentcreator/status` | 5.0 | `creator status` | done |  |
| `torrentcreator/torrentFile` | 5.0 | `creator download` | done |  |

## Client data (`clientdata/*`)

| Endpoint | Since | Command | Status | Notes |
|---|---|---|---|---|
| `clientdata/load` | 5.2 | `app clientdata get` | done |  |
| `clientdata/store` | 5.2 | `app clientdata set` | done |  |

## Summary

| Status | Endpoints |
|---|---|
| covered by a field | 2 |
| done | 127 |
| internal | 2 |
| out of scope | 1 |
| **total** | **132** |

## Commands with no endpoint of their own

| Command | What it does |
|---|---|
| `config path` | Print where the config file is. No network access. |
| `config remove` | Delete a connection profile. No network access. |
| `config set` | Create or update a connection profile. No network access. |
| `config show` | Show the profiles and the connection the current settings resolve to, with secrets redacted. No network access. |
| `config use` | Set the default profile. No network access. |
| `schema` | Describe commands, flags, output schemas, and error codes as JSON. No network access. |
| `version` | Print the qbt-ai version. No network access. |
| `wait` | Polls `torrents/info` until the selected torrents reach a condition or the timeout expires. |
| `status` | One call that combines `app/version`, `app/webapiVersion`, and `sync/maindata`. |
