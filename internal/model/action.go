// Package model holds the types that qbt-ai writes to stdout and the mapping
// from qBittorrent's API responses to them. These types are the output
// contract: renaming or removing a field here is a breaking change and fails
// the schema golden test.
package model

import "fmt"

// TorrentTarget is the summary of one torrent that a command would affect.
type TorrentTarget struct {
	Hash        string `json:"hash"`
	Name        string `json:"name"`
	Size        int64  `json:"size" desc:"Bytes."`
	State       string `json:"state"`
	Category    string `json:"category"`
	ContentPath string `json:"content_path"`
}

// TorrentAction is the result of every command that changes torrents.
type TorrentAction struct {
	Action  string          `json:"action" desc:"Stable identifier of the operation, for example torrent.stop."`
	DryRun  bool            `json:"dry_run" desc:"True when --dry-run was given and nothing was sent to the server."`
	Count   int             `json:"count" desc:"Number of torrents affected."`
	Hashes  []string        `json:"hashes" desc:"Full hashes of the torrents affected."`
	Params  map[string]any  `json:"params,omitempty" desc:"The change that was requested, for example {\"delete_files\": true}."`
	Targets []TorrentTarget `json:"targets,omitempty" desc:"Present with --dry-run: the torrents that would be affected."`

	message   string
	totalSize int64
}

// NewTorrentAction builds the result for an operation over targets.
func NewTorrentAction(action string, targets []TorrentTarget, params map[string]any) *TorrentAction {
	a := &TorrentAction{Action: action, Count: len(targets), Hashes: make([]string, 0, len(targets)), Params: params}
	for _, t := range targets {
		a.Hashes = append(a.Hashes, t.Hash)
		a.totalSize += t.Size
	}
	a.Targets = targets
	return a
}

// WithMessage sets the sentence used in a confirmation_required error.
func (a *TorrentAction) WithMessage(format string, args ...any) *TorrentAction {
	a.message = fmt.Sprintf(format, args...)
	return a
}

// ConfirmMessage describes what would happen, for confirmation_required.
func (a *TorrentAction) ConfirmMessage() string {
	if a.message != "" {
		return a.message
	}
	return fmt.Sprintf("%s would affect %d torrent(s)", a.Action, a.Count)
}

// ConfirmDetails is the `details` object of a confirmation_required error.
func (a *TorrentAction) ConfirmDetails() map[string]any {
	d := map[string]any{
		"action":     a.Action,
		"count":      a.Count,
		"total_size": a.totalSize,
		"targets":    a.Targets,
	}
	if len(a.Params) > 0 {
		d["params"] = a.Params
	}
	return d
}

// Finalize prepares the document for output: a dry run keeps the target
// summaries, a real run drops them.
func (a *TorrentAction) Finalize(dryRun bool) {
	a.DryRun = dryRun
	if !dryRun {
		a.Targets = nil
	}
}

// Change is one setting that a command changes.
type Change struct {
	Key  string `json:"key"`
	From any    `json:"from" desc:"Value before the change; null when unknown."`
	To   any    `json:"to" desc:"Value after the change."`
}

// Action is the result of every command that changes something other than
// torrents: categories, tags, settings, RSS items, search plugins, profiles.
type Action struct {
	Action  string         `json:"action" desc:"Stable identifier of the operation, for example category.create."`
	DryRun  bool           `json:"dry_run" desc:"True when --dry-run was given and nothing was sent to the server."`
	Count   int            `json:"count" desc:"Number of objects affected."`
	Items   []string       `json:"items" desc:"Names, paths, or ids of the objects affected."`
	Changes []Change       `json:"changes,omitempty" desc:"For settings: each key with its old and new value."`
	Params  map[string]any `json:"params,omitempty" desc:"The change that was requested."`
	Result  map[string]any `json:"result,omitempty" desc:"Data produced by the operation, when there is any."`

	message string
}

// NewAction builds the result for an operation over the named items.
func NewAction(action string, items ...string) *Action {
	if items == nil {
		items = []string{}
	}
	return &Action{Action: action, Count: len(items), Items: items}
}

// WithParams records the requested change.
func (a *Action) WithParams(p map[string]any) *Action { a.Params = p; return a }

// WithChanges records old and new values and sets Count to their number.
func (a *Action) WithChanges(ch []Change) *Action {
	a.Changes = ch
	a.Count = len(ch)
	if len(a.Items) == 0 {
		for _, c := range ch {
			a.Items = append(a.Items, c.Key)
		}
	}
	return a
}

// WithMessage sets the sentence used in a confirmation_required error.
func (a *Action) WithMessage(format string, args ...any) *Action {
	a.message = fmt.Sprintf(format, args...)
	return a
}

// ConfirmMessage describes what would happen, for confirmation_required.
func (a *Action) ConfirmMessage() string {
	if a.message != "" {
		return a.message
	}
	return fmt.Sprintf("%s would affect %d item(s)", a.Action, a.Count)
}

// ConfirmDetails is the `details` object of a confirmation_required error.
func (a *Action) ConfirmDetails() map[string]any {
	d := map[string]any{"action": a.Action, "count": a.Count, "items": a.Items}
	if len(a.Changes) > 0 {
		d["changes"] = a.Changes
	}
	if len(a.Params) > 0 {
		d["params"] = a.Params
	}
	return d
}

// Finalize prepares the document for output.
func (a *Action) Finalize(dryRun bool) { a.DryRun = dryRun }
