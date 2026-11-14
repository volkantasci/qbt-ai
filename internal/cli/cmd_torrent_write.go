package cli

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// simpleTorrentSpec builds a command that posts the selected hashes to one
// endpoint with no other parameters.
func simpleTorrentSpec(path, summary, long, action, endpoint string, examples ...string) *Spec {
	return &Spec{
		Path:      path,
		Summary:   summary,
		Long:      long,
		Selectors: true,
		Mutating:  true,
		Confirm:   ConfirmBulk,
		Endpoints: []string{"torrents/info", "torrents/" + endpoint},
		Output:    model.TorrentAction{},
		Examples:  examples,
		Run: func(c *Ctx) (any, error) {
			return runTorrentPost(c, action, endpoint, nil, nil)
		},
	}
}

// runTorrentPost resolves the selectors, passes the confirmation gate, and
// posts the hashes to torrents/<endpoint>.
func runTorrentPost(c *Ctx, action, endpoint string, params map[string]any, form url.Values) (any, error) {
	sel, err := c.resolve(true)
	if err != nil {
		return nil, err
	}
	act := model.NewTorrentAction(action, model.Targets(sel.torrents), params).
		WithMessage("`%s` would affect %d torrent(s)", c.Spec.Path, len(sel.torrents))
	if doc, err, stop := c.gate(act, sel.bulk); stop {
		return doc, err
	}
	if act.Count == 0 {
		return act, nil
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := client.TorrentsPost(c, endpoint, act.Hashes, form); err != nil {
		if e := output.AsError(err); e.Code == output.CodeConflict && strings.HasSuffix(endpoint, "Prio") {
			e.Message = "torrent queueing is disabled in qBittorrent, so there is no queue to reorder"
			return nil, e.WithHint("Enable it with `qbt-ai app prefs set queueing_enabled=true --yes`, then retry.")
		}
		return nil, err
	}
	return act, nil
}

var _ = register(func() []*Spec {
	queueLong := "Queue commands only work when torrent queueing is enabled in qBittorrent; otherwise they fail with " +
		"`conflict`. `queue_position` in `torrent list` shows the result."
	return []*Spec{
		simpleTorrentSpec("torrent start", "Start (resume) torrents",
			"Starting a torrent that is already running is harmless. To start regardless of queue limits use `torrent set --force-start true`.",
			"torrent.start", "start",
			"qbt-ai torrent start 8c2127", "qbt-ai torrent start --filter stopped --yes"),
		simpleTorrentSpec("torrent stop", "Stop (pause) torrents",
			"The torrent stays in the list with its data; nothing is deleted.",
			"torrent.stop", "stop",
			"qbt-ai torrent stop 8c2127", "qbt-ai torrent stop --category movies --dry-run"),
		simpleTorrentSpec("torrent recheck", "Re-verify downloaded data against the torrent's hashes",
			"Use after `missingFiles` or `error` states, or when data was changed outside qBittorrent. The torrent goes through "+
				"a checking state; `qbt-ai wait <hash> --until completed` returns when it is verified complete.",
			"torrent.recheck", "recheck",
			"qbt-ai torrent recheck 8c2127"),
		simpleTorrentSpec("torrent queue top", "Move torrents to the top of the queue", queueLong, "torrent.queue.top", "topPrio", "qbt-ai torrent queue top 8c2127"),
		simpleTorrentSpec("torrent queue bottom", "Move torrents to the bottom of the queue", queueLong, "torrent.queue.bottom", "bottomPrio", "qbt-ai torrent queue bottom 8c2127"),
		simpleTorrentSpec("torrent queue up", "Move torrents one position up in the queue", queueLong, "torrent.queue.up", "increasePrio", "qbt-ai torrent queue up 8c2127"),
		simpleTorrentSpec("torrent queue down", "Move torrents one position down in the queue", queueLong, "torrent.queue.down", "decreasePrio", "qbt-ai torrent queue down 8c2127"),
		{
			Path:    "torrent reannounce",
			Summary: "Announce to trackers now instead of waiting for the next scheduled announce",
			Long: "Useful after adding a torrent to a private tracker, or when `torrent show` reports a tracker as " +
				"not_working. With --tracker, only those tracker URLs are contacted (qBittorrent 5.2+).",
			Selectors: true,
			Mutating:  true,
			Confirm:   ConfirmBulk,
			Endpoints: []string{"torrents/info", "torrents/reannounce"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent reannounce 8c2127", "qbt-ai torrent reannounce 8c2127 --tracker https://tracker.example/announce"},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringArray("tracker", nil, "Only announce to this tracker URL (repeatable; qBittorrent 5.2+)")
			},
			Run: func(c *Ctx) (any, error) {
				trackers := c.StringArray("tracker")
				if len(trackers) == 0 {
					return runTorrentPost(c, "torrent.reannounce", "reannounce", nil, nil)
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`torrent reannounce --tracker`"); err != nil {
					return nil, err
				}
				escaped := make([]string, len(trackers))
				for i, t := range trackers {
					escaped[i] = url.QueryEscape(t)
				}
				return runTorrentPost(c, "torrent.reannounce", "reannounce",
					map[string]any{"trackers": trackers}, url.Values{"urls": {strings.Join(escaped, "|")}})
			},
		},
		{
			Path:    "torrent delete",
			Summary: "Remove torrents from qBittorrent, optionally deleting their files",
			Long: "Always needs --yes. Without it the command changes nothing and fails with `confirmation_required`, listing " +
				"the torrents that would be removed with their sizes and paths; show that list to the user before re-running " +
				"with --yes. Without --delete-files the downloaded data stays on disk. With --delete-files the data is " +
				"deleted permanently and cannot be recovered: get the user's explicit approval for that.",
			Selectors: true,
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"torrents/info", "torrents/delete"},
			Output:    model.TorrentAction{},
			Examples: []string{
				"qbt-ai torrent delete 8c2127 --dry-run",
				"qbt-ai torrent delete 8c2127 --yes",
				"qbt-ai torrent delete --category old --delete-files --dry-run",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("delete-files", false, "Also delete the downloaded data from disk (irreversible)")
			},
			Run: runTorrentDelete,
		},
		{
			Path:    "torrent move",
			Summary: "Move torrents' data to another directory on the server",
			Long: "Sets the save location and moves the files there. This turns automatic torrent management off for the " +
				"selected torrents, because an explicit location overrides the category's path. The directory is created " +
				"if needed. Moving is asynchronous: the state is `moving` until it finishes " +
				"(`qbt-ai wait <hash> --until state:stalledUP` or check `save_path`).",
			Selectors: true,
			Mutating:  true,
			Confirm:   ConfirmBulk,
			Endpoints: []string{"torrents/info", "torrents/setLocation"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent move 8c2127 --to /downloads/archive", "qbt-ai torrent move --category movies --to /mnt/big/movies --dry-run"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("to", "", "Destination directory on the server (required)")
			},
			Run: func(c *Ctx) (any, error) {
				to := strings.TrimSpace(c.String("to"))
				if to == "" {
					return nil, c.invalid("`torrent move` needs --to PATH").
						WithHint("Pass --to with an absolute directory on the qBittorrent server. `qbt-ai app ls /` lists server directories.")
				}
				doc, err := runTorrentPost(c, "torrent.move", "setLocation", map[string]any{"to": to}, url.Values{"location": {to}})
				return doc, pathError(err, to)
			},
		},
		{
			Path:    "torrent rename",
			Summary: "Change the display name of a torrent",
			Long:    "Changes only the name shown in qBittorrent. Files on disk keep their names; use `torrent files rename` for those.",
			Args: []Arg{
				{Name: "hash", Required: true, Desc: "Torrent hash or unique prefix"},
				{Name: "name", Required: true, Desc: "New display name"},
			},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/rename"},
			Output:    model.TorrentAction{},
			Examples:  []string{`qbt-ai torrent rename 8c2127 "Debian 13.1 netinst"`},
			Run: func(c *Ctx) (any, error) {
				name := strings.TrimSpace(c.Args[1])
				if name == "" {
					return nil, c.invalid("the new name must not be empty")
				}
				t, err := c.resolveOne(c.Args[0])
				if err != nil {
					return nil, err
				}
				act := model.NewTorrentAction("torrent.rename", model.Targets([]qbt.Torrent{t}), map[string]any{"name": name, "previous_name": t.Name})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, _ := c.Client()
				if _, err := client.Post(c, "torrents/rename", url.Values{"hash": {t.Hash}, "name": {name}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "torrent export",
			Summary:   "Save a torrent's .torrent file to a local path",
			Long:      "Fails with `conflict` while the torrent has no metadata yet (a magnet that has not resolved).",
			Args:      []Arg{{Name: "hash", Required: true, Desc: "Torrent hash or unique prefix"}},
			Endpoints: []string{"torrents/info", "torrents/export"},
			Output:    model.FileWritten{},
			Examples:  []string{"qbt-ai torrent export 8c2127 --output ./debian.torrent"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("output", "", "Local file to write (required)")
				fs.Bool("overwrite", false, "Replace the file if it already exists")
			},
			Run: func(c *Ctx) (any, error) {
				t, err := c.resolveOne(c.Args[0])
				if err != nil {
					return nil, err
				}
				client, _ := c.Client()
				return downloadToFile(c, "torrent.export", "torrents/export", url.Values{"hash": {t.Hash}}, &t.Hash, &t.Name, func(e *output.Error) *output.Error {
					if e.Code == output.CodeConflict {
						return e.WithHint("The torrent has no metadata yet. Wait for it with `qbt-ai wait %s --until metadata`, then export again.", short(t.Hash))
					}
					return e
				}, client)
			},
		},
	}
})

func short(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

// pathError adds path guidance to errors from endpoints that take a server
// directory.
func pathError(err error, path string) error {
	if err == nil {
		return nil
	}
	e := output.AsError(err)
	switch e.Code {
	case output.CodeConflict:
		e.Message = "qBittorrent cannot create or use the directory " + strconv.Quote(path)
		return e.WithDetail("path", path).
			WithHint("The path must be an absolute directory that the qBittorrent process can create and write to. List server directories with `qbt-ai app ls /`.")
	case output.CodeForbidden:
		return e.WithDetail("path", path).
			WithHint("qBittorrent cannot write to %q. Choose a writable directory; `qbt-ai app ls /` lists server directories.", path)
	}
	return err
}

// downloadToFile streams an endpoint's response into the file named by
// --output. It refuses to overwrite unless --overwrite is given, and writes
// through a temporary file so a failed download leaves nothing behind.
func downloadToFile(c *Ctx, action, endpoint string, query url.Values, hash, name *string, refine func(*output.Error) *output.Error, client *qbt.Client) (any, error) {
	out := strings.TrimSpace(c.String("output"))
	if out == "" {
		return nil, c.invalid("`%s` needs --output FILE", c.Spec.Path).
			WithHint("Pass --output with the local path to write. The content is never printed to stdout.")
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return nil, c.invalid("invalid --output path %q: %v", out, err)
	}
	if info, err := os.Stat(abs); err == nil {
		if info.IsDir() {
			return nil, c.invalid("--output %q is a directory", out).WithHint("Pass a file path, for example %s.", filepath.Join(out, "file.torrent"))
		}
		if !c.Bool("overwrite") {
			return nil, output.Errorf(output.CodeConflict, "%s already exists", abs).
				WithDetail("path", abs).
				WithHint("Choose another --output path, or add --overwrite to replace the existing file.")
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".qbt-ai-*")
	if err != nil {
		return nil, output.Errorf(output.CodeInvalidArgument, "cannot write to %s: %v", filepath.Dir(abs), err).
			WithHint("Choose an --output path in an existing, writable directory.")
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op once the file has been renamed into place
	n, err := client.Download(c, endpoint, query, tmp)
	if cerr := tmp.Close(); err == nil && cerr != nil {
		err = output.Errorf(output.CodeInternal, "cannot write %s: %v", abs, cerr)
	}
	if err != nil {
		if refine != nil {
			return nil, refine(output.AsError(err))
		}
		return nil, err
	}
	if err := os.Rename(tmp.Name(), abs); err != nil {
		return nil, output.Errorf(output.CodeInternal, "cannot move the download into place at %s: %v", abs, err)
	}
	return model.FileWritten{Action: action, Hash: hash, Name: name, Path: abs, Size: n}, nil
}

func runTorrentDelete(c *Ctx) (any, error) {
	deleteFiles := c.Bool("delete-files")
	sel, err := c.resolve(true)
	if err != nil {
		return nil, err
	}
	act := model.NewTorrentAction("torrent.delete", model.Targets(sel.torrents), map[string]any{"delete_files": deleteFiles})
	var size int64
	for _, t := range sel.torrents {
		size += t.Size
	}
	if deleteFiles {
		act.WithMessage("torrent delete would remove %d torrent(s) and permanently delete their files (%d bytes)", act.Count, size)
	} else {
		act.WithMessage("torrent delete would remove %d torrent(s) from qBittorrent and keep their files on disk", act.Count)
	}
	if doc, err, stop := c.gate(act, sel.bulk); stop {
		return doc, err
	}
	if act.Count == 0 {
		return act, nil
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := client.TorrentsPost(c, "delete", act.Hashes, url.Values{"deleteFiles": {strconv.FormatBool(deleteFiles)}}); err != nil {
		return nil, err
	}
	return act, nil
}
