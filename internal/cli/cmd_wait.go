package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// waitUnit is the length of one "second" of --timeout and --interval. Tests
// shorten it so that waiting scenarios run in milliseconds.
var waitUnit = time.Second

var waitConditions = []string{"metadata", "completed", "seeding", "stopped", "removed"}

var torrentStates = []string{
	"error", "missingFiles", "uploading", "stoppedUP", "queuedUP", "stalledUP", "checkingUP", "forcedUP",
	"downloading", "metaDL", "forcedMetaDL", "stoppedDL", "queuedDL", "stalledDL", "checkingDL", "forcedDL",
	"checkingResumeData", "moving", "unknown",
}

var _ = register(func() []*Spec {
	return []*Spec{{
		Path:    "wait",
		Summary: "Block until the selected torrents reach a condition, with a timeout",
		Long: "Use this instead of polling `torrent list` in a loop. Conditions: `metadata` (a magnet has resolved), " +
			"`completed` (download finished), `seeding` (finished and not stopped), `stopped`, `removed`, or " +
			"`state:NAME` for an exact qBittorrent state such as state:stalledUP. All selected torrents must meet the " +
			"condition unless --any is given.\n\n" +
			"The command fails fast instead of waiting for something that cannot happen: `wait_failed` when a torrent " +
			"enters `error` or `missingFiles`, disappears, or is stopped while a download condition is awaited; " +
			"`timeout` when --timeout seconds pass. Both errors carry the last observed state of every torrent in " +
			"details.torrents, so no extra call is needed to see what happened.\n\n" +
			"For `removed`, pass full hashes: a full hash that no longer exists counts as removed, so the command also " +
			"works right after `torrent delete`.\n\n" +
			"Here --timeout is the overall deadline for the wait (default 600; 0 checks once). The per-request timeout " +
			"comes from QBT_AI_TIMEOUT or the profile.",
		Selectors: true,
		Endpoints: []string{"torrents/info"},
		Output:    model.WaitResult{},
		Examples: []string{
			"qbt-ai wait 8c2127 --until completed --timeout 3600",
			"qbt-ai wait 8c2127 --until metadata --timeout 120",
			"qbt-ai wait --category linux --until seeding --any",
			"qbt-ai wait 8c2127 --until removed --timeout 30",
		},
		Flags: func(fs *pflag.FlagSet) {
			fs.String("until", "", "Condition to wait for: metadata, completed, seeding, stopped, removed, or state:NAME (required)")
			fs.Int("timeout", 600, "Overall deadline in seconds; 0 checks once and returns")
			fs.Int("interval", 2, "Seconds between checks")
			fs.Bool("any", false, "Return as soon as one selected torrent meets the condition")
		},
		Columns: []string{"hash", "name", "state", "progress", "dl_speed", "eta_seconds", "satisfied"},
		Run:     runWait,
	}}
})

func isUploadState(s string) bool {
	switch s {
	case "uploading", "stalledUP", "stoppedUP", "queuedUP", "forcedUP":
		return true
	}
	return false
}

// satisfied reports whether a torrent meets the condition. present is false
// when the torrent is no longer in the list.
func satisfied(cond string, t qbt.Torrent, present bool) bool {
	if cond == "removed" {
		return !present
	}
	if !present {
		return false
	}
	switch cond {
	case "metadata":
		return model.FromAPI(t).HasMetadata
	case "completed":
		return isUploadState(t.State)
	case "seeding":
		return isUploadState(t.State) && t.State != "stoppedUP"
	case "stopped":
		return t.State == "stoppedDL" || t.State == "stoppedUP"
	}
	return strings.TrimPrefix(cond, "state:") == t.State
}

// hopeless explains why a torrent can no longer reach the condition, or
// returns "" while it still can.
func hopeless(cond string, t qbt.Torrent, present bool) (reason, hint string) {
	h := short(t.Hash)
	if !present {
		if cond == "removed" {
			return "", ""
		}
		return "the torrent was removed from qBittorrent", "It no longer exists; add it again if it is still wanted."
	}
	awaited := strings.TrimPrefix(cond, "state:")
	if t.State == awaited {
		return "", ""
	}
	switch t.State {
	case "error":
		return "the torrent is in the error state",
			fmt.Sprintf("Inspect it with `qbt-ai torrent show %s` and `qbt-ai log main --levels warning,critical`. A full disk or an unwritable save path are the usual causes.", h)
	case "missingFiles":
		return "the torrent's files are missing from disk",
			fmt.Sprintf("Restore the files or point the torrent at them with `qbt-ai torrent move %s --to PATH`, then `qbt-ai torrent recheck %s`. To download again from scratch, recheck and start it.", h, h)
	case "stoppedDL":
		switch cond {
		case "completed", "seeding":
			return "the torrent is stopped before finishing, so it will not make progress",
				fmt.Sprintf("Start it with `qbt-ai torrent start %s`, then wait again.", h)
		case "metadata":
			if !model.FromAPI(t).HasMetadata {
				return "the torrent is stopped before its metadata arrived",
					fmt.Sprintf("Start it with `qbt-ai torrent start %s`, then wait again.", h)
			}
		}
	case "stoppedUP":
		if cond == "seeding" {
			return "the torrent is complete but stopped, so it is not seeding",
				fmt.Sprintf("Start it with `qbt-ai torrent start %s`.", h)
		}
	}
	return "", ""
}

func waitSnapshot(cond string, order []string, names map[string]string, now map[string]qbt.Torrent) []model.WaitTorrent {
	out := make([]model.WaitTorrent, 0, len(order))
	for _, h := range order {
		t, present := now[h]
		if !present {
			out = append(out, model.WaitTorrent{Hash: h, Name: names[h], State: "removed", Satisfied: cond == "removed"})
			continue
		}
		m := model.FromAPI(t)
		out = append(out, model.WaitTorrent{
			Hash: t.Hash, Name: t.Name, State: t.State, Progress: t.Progress, DLSpeed: t.DLSpeed,
			ETASeconds: m.ETASeconds, NumSeeds: t.NumSeeds, HasMetadata: m.HasMetadata,
			SavePath: t.SavePath, ContentPath: t.ContentPath, Satisfied: satisfied(cond, t, true),
		})
	}
	return out
}

func runWait(c *Ctx) (any, error) {
	cond := c.String("until")
	valid := contains(waitConditions, cond)
	if strings.HasPrefix(cond, "state:") {
		valid = contains(torrentStates, strings.TrimPrefix(cond, "state:"))
	}
	if !valid {
		if cond == "" {
			return nil, c.invalid("`wait` needs --until CONDITION").
				WithHint("Use --until with one of: %s, or state:NAME (for example state:stalledUP).", strings.Join(waitConditions, ", "))
		}
		return nil, c.invalid("unknown wait condition %q", cond).
			WithDetail("conditions", waitConditions).WithDetail("states", torrentStates).
			WithHint("Use one of: %s, or state:NAME where NAME is one of: %s.", strings.Join(waitConditions, ", "), strings.Join(torrentStates, ", "))
	}
	timeout, interval := c.Int("timeout"), c.Int("interval")
	if timeout < 0 {
		return nil, c.invalid("--timeout must not be negative, got %d", timeout)
	}
	if interval < 1 {
		return nil, c.invalid("--interval must be at least 1 second, got %d", interval)
	}
	anyOne := c.Bool("any")

	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	var order []string
	names := map[string]string{}
	var initial []qbt.Torrent
	if full := fullHashes(c); cond == "removed" && full != nil {
		// Waiting for a removal usually follows a delete that has already
		// taken effect. A full hash that is not there is simply "removed",
		// not an unknown torrent.
		order = full
		if initial, err = client.Torrents(c, qbt.ListOptions{Hashes: order}); err != nil {
			return nil, err
		}
	} else {
		sel, err := c.resolve(true)
		if err != nil {
			if e := output.AsError(err); cond == "removed" && e.Code == output.CodeNotFound {
				return nil, e.WithHint("If the torrent was just deleted it is already gone. To wait for a removal, pass the full hash: an abbreviated one cannot be told apart from a typo once the torrent no longer exists.")
			}
			return nil, err
		}
		if len(sel.torrents) == 0 {
			return nil, output.Errorf(output.CodeNotFound, "the selectors match no torrents, so there is nothing to wait for").
				WithHint("%s", listHint)
		}
		order, initial = sel.hashes(), sel.torrents
	}
	for _, t := range initial {
		names[t.Hash] = t.Name
	}

	start := time.Now()
	elapsed := func() int64 { return int64(time.Since(start) / waitUnit) }
	current := initial
	// qBittorrent refreshes torrent states on an interval (1.5 s by default),
	// so a torrent that was started a moment ago still reports a stopped
	// state for a while. A stopped state therefore only counts as a failure
	// once it has lasted for stopGrace, or when the deadline arrives first.
	stoppedSince := map[string]time.Time{}
	const stopGraceUnits = 5
	for {
		now := map[string]qbt.Torrent{}
		for _, t := range current {
			now[t.Hash] = t
		}
		snap := waitSnapshot(cond, order, names, now)
		met := 0
		for _, s := range snap {
			if s.Satisfied {
				met++
			}
		}
		if met == len(snap) || (anyOne && met > 0) {
			return model.WaitResult{Condition: cond, Reached: true, ElapsedSeconds: elapsed(), Torrents: snap}, nil
		}
		// Fail fast on torrents that can no longer get there. With --any,
		// only give up when none of them can.
		var failures []map[string]any
		var firstHint string
		for i, h := range order {
			if snap[i].Satisfied {
				continue
			}
			t, present := now[h]
			if !present {
				t = qbt.Torrent{Hash: h}
			}
			if reason, hint := hopeless(cond, t, present); reason != "" {
				if present && (t.State == "stoppedDL" || t.State == "stoppedUP") {
					since, seen := stoppedSince[h]
					if !seen {
						since = time.Now()
						stoppedSince[h] = since
					}
					deadline := time.Since(start) >= time.Duration(timeout)*waitUnit
					if time.Since(since) < stopGraceUnits*waitUnit && !deadline {
						continue
					}
				}
				failures = append(failures, map[string]any{"hash": h, "name": names[h], "state": snap[i].State, "reason": reason})
				if firstHint == "" {
					firstHint = hint
				}
			}
		}
		if len(failures) > 0 && (!anyOne || len(failures) == len(snap)-met) {
			e := output.Errorf(output.CodeWaitFailed, "%q cannot be reached: %s (%s)", cond, failures[0]["reason"], failures[0]["name"]).
				WithHint("%s", firstHint)
			e.Details = map[string]any{"condition": cond, "elapsed_seconds": elapsed(), "failed": failures, "torrents": snap}
			return nil, e
		}
		if time.Since(start) >= time.Duration(timeout)*waitUnit {
			pending := []string{}
			for _, s := range snap {
				if !s.Satisfied {
					pending = append(pending, s.Hash)
				}
			}
			e := output.Errorf(output.CodeTimeout, "%d of %d torrent(s) did not reach %q within %d seconds", len(pending), len(snap), cond, timeout).
				WithHint("details.torrents shows the last state. If progress is advancing, wait again with a larger --timeout; if it is stuck (no seeds, stalledDL, metaDL), diagnose with `qbt-ai torrent show %s`.", short(pending[0]))
			e.Details = map[string]any{"condition": cond, "elapsed_seconds": elapsed(), "pending": pending, "torrents": snap}
			return nil, e
		}
		for _, h := range order {
			if t, present := now[h]; !present || (t.State != "stoppedDL" && t.State != "stoppedUP") {
				delete(stoppedSince, h)
			}
		}
		if c.app.g.verbose {
			for _, s := range snap {
				fmt.Fprintf(c.Stderr, "qbt-ai: waiting for %s: %s %s %.1f%%\n", cond, short(s.Hash), s.State, s.Progress*100)
			}
		}
		remaining := time.Duration(timeout)*waitUnit - time.Since(start)
		sleep := time.Duration(interval) * waitUnit
		if sleep > remaining {
			sleep = remaining
		}
		select {
		case <-c.Done():
			e := output.Errorf(output.CodeTimeout, "the wait for %q was interrupted after %d seconds", cond, elapsed()).
				WithHint("Run the same command again to keep waiting.")
			e.Details = map[string]any{"condition": cond, "elapsed_seconds": elapsed(), "torrents": snap}
			return nil, e
		case <-time.After(sleep):
		}
		current, err = client.Torrents(c, qbt.ListOptions{Hashes: order})
		if err != nil {
			return nil, err
		}
	}
}

// fullHashes returns the positional arguments when the command line selects
// torrents only by complete hashes (40 or 64 hex characters), else nil.
func fullHashes(c *Ctx) []string {
	if len(c.Args) == 0 || c.Bool("all") || c.String("filter") != "" || c.String("name") != "" || c.Changed("category") || c.Changed("tag") {
		return nil
	}
	out := make([]string, 0, len(c.Args))
	for _, a := range c.Args {
		h := strings.ToLower(strings.TrimSpace(a))
		if (len(h) != 40 && len(h) != 64) || !isHex(h) {
			return nil
		}
		out = append(out, h)
	}
	return out
}
