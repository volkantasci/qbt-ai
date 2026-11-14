# Torrent states

`state` in `torrent list`, `torrent show`, and `wait` is qBittorrent's own
state name. This table says what each one means and what, if anything, to do.

Names ending in `DL` are for torrents that are not complete yet; names ending
in `UP` are for complete ones.

| State | Meaning | What to do |
|---|---|---|
| `downloading` | Downloading, and data is arriving | Nothing. `eta_seconds` and `dl_speed` show progress |
| `stalledDL` | Wants to download, but no connected peer is sending | Check `num_seeds` and `availability` with `torrent show`. Below 1.0 availability means the swarm does not hold a complete copy |
| `metaDL` | A magnet link that is still fetching its metadata | Wait with `wait <hash> --until metadata`. If it never arrives, no reachable peer has it |
| `forcedMetaDL` | Same as `metaDL`, with force start on | As above |
| `queuedDL` | Waiting for a download slot (queueing is on) | `torrent queue top <hash>`, `torrent set <hash> --force-start true`, or raise `max_active_downloads` |
| `stoppedDL` | Stopped before finishing | `torrent start <hash>` |
| `checkingDL` | Verifying existing data of an incomplete torrent | Wait; it continues by itself |
| `forcedDL` | Downloading with force start, ignoring queue limits | Nothing |
| `uploading` | Complete, and uploading to someone | Nothing |
| `stalledUP` | Complete and seeding, with nobody downloading right now | Nothing. This is the normal state of a finished torrent |
| `queuedUP` | Complete, waiting for an upload slot | Nothing, or raise `max_active_uploads` |
| `stoppedUP` | Complete and stopped. Not seeding | `torrent start <hash>` to seed again |
| `checkingUP` | Verifying the data of a complete torrent | Wait |
| `forcedUP` | Seeding with force start | Nothing |
| `checkingResumeData` | Loading at startup | Wait a few seconds |
| `moving` | Files are being moved to a new location | Wait. `save_path` already shows the destination |
| `missingFiles` | The files are not where qBittorrent expects them | Restore them, or `torrent move <hash> --to PATH` to where they are, then `torrent recheck <hash>` |
| `error` | qBittorrent stopped the torrent after a disk or I/O error | `log main --levels warning,critical` names the cause. Check `free_space` in `status` and that the save path is writable, fix it, then `torrent start <hash>` |
| `unknown` | qBittorrent could not classify it | Read it again after a few seconds |

## `--filter` groups

`--filter` selects groups of states, as qBittorrent's own sidebar does:

| Filter | States it includes |
|---|---|
| `downloading` | every incomplete state, including `stoppedDL` and `queuedDL` |
| `seeding` | complete and not stopped |
| `completed` | every complete state, including `stoppedUP` |
| `stopped` | `stoppedDL`, `stoppedUP` |
| `running` | everything that is not stopped |
| `active` | transferring right now (speed above zero) |
| `inactive` | not transferring right now |
| `stalled`, `stalled_downloading`, `stalled_uploading` | `stalledDL` and/or `stalledUP` |
| `checking` | the three checking states |
| `moving` | `moving` |
| `errored` | `error`, `missingFiles` |

`downloading` therefore includes paused downloads. For "what is actually
downloading now" use `--filter active`, or `--filter running` combined with
reading `state`.

## Fields that explain a slow or stuck download

From `torrent show <hash>`:

| Field | Reading it |
|---|---|
| `num_seeds`, `num_leechs` | Peers connected right now |
| `seeds_total`, `peers_total` | Peers known in the swarm. Zero seeds in total means nobody is offering it |
| `availability` | Copies of the torrent available among connected peers. Below 1 means some pieces are not available from anyone connected. `null` on an incomplete torrent means the same as 0 |
| `queue_position` | Order among incomplete torrents. It only holds a torrent back while `queueing_enabled` in `status` is true and the state is `queuedDL` |
| `trackers[].status` | `working`, `not_working`, `not_contacted`, `updating`, `tracker_error`, `unreachable`, `disabled` |
| `trackers[].message` | The tracker's own words. This is where "unregistered torrent", "passkey invalid", or a ratio rule shows up |
| `dl_limit`, and `dl_limit` in `status` | A per-torrent or global limit may be the cause of a slow download |
| `eta_seconds` | `null` when qBittorrent has no estimate, which is normal while stalled |

The first three trackers in the list, `** [DHT] **`, `** [PeX] **`, and
`** [LSD] **`, are peer discovery mechanisms rather than trackers. `disabled`
there means the mechanism is off in the settings or the torrent is private.
