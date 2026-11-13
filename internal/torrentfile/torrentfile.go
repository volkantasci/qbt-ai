package torrentfile

import (
	"crypto/sha1" //nolint:gosec // BitTorrent v1 info hashes are SHA-1 by specification
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Hashes are the identifiers of a torrent.
type Hashes struct {
	// ID is the hash qBittorrent uses as the torrent's identifier: the v1
	// info hash when there is one, else the v2 hash truncated to 160 bits.
	ID string
	V1 string
	V2 string
}

// Info is what can be learned from a .torrent file without the server.
type Info struct {
	Hashes
	Name string
}

// Parse extracts the info hashes and name from .torrent file content.
func Parse(data []byte) (*Info, error) {
	top, err := dictEntries(data, 0)
	if err != nil {
		return nil, errors.New("not a valid .torrent file (malformed bencode)")
	}
	infoSpan, ok := top["info"]
	if !ok {
		return nil, errors.New("not a valid .torrent file (no info dictionary)")
	}
	raw := data[infoSpan.start:infoSpan.end]
	info, err := dictEntries(data, infoSpan.start)
	if err != nil {
		return nil, errors.New("not a valid .torrent file (malformed info dictionary)")
	}

	out := &Info{}
	if s, ok := info["name"]; ok {
		if name, _, err := readString(data, s.start); err == nil {
			out.Name = name
		}
	}
	version := 1
	if s, ok := info["meta version"]; ok {
		text := string(data[s.start:s.end])
		if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(text, "i"), "e")); err == nil {
			version = n
		}
	}
	_, hasPieces := info["pieces"]
	if version >= 2 {
		sum := sha256.Sum256(raw)
		out.V2 = hex.EncodeToString(sum[:])
	}
	if version < 2 || hasPieces { // v1 or hybrid
		sum := sha1.Sum(raw) //nolint:gosec
		out.V1 = hex.EncodeToString(sum[:])
	}
	out.ID = idFor(out.V1, out.V2)
	return out, nil
}

func idFor(v1, v2 string) string {
	if v1 != "" {
		return v1
	}
	if len(v2) >= 40 {
		return v2[:40]
	}
	return ""
}

// IsMagnet reports whether s is a magnet link.
func IsMagnet(s string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "magnet:")
}

// ParseMagnet extracts the info hashes and display name from a magnet link.
func ParseMagnet(link string) (*Info, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !strings.EqualFold(u.Scheme, "magnet") {
		return nil, errors.New("not a magnet link")
	}
	q := u.Query()
	out := &Info{Name: q.Get("dn")}
	for _, xt := range q["xt"] {
		lower := strings.ToLower(xt)
		switch {
		case strings.HasPrefix(lower, "urn:btih:"):
			h := xt[len("urn:btih:"):]
			switch len(h) {
			case 40:
				if _, err := hex.DecodeString(h); err == nil {
					out.V1 = strings.ToLower(h)
				}
			case 32:
				if raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(h)); err == nil {
					out.V1 = hex.EncodeToString(raw)
				}
			}
		case strings.HasPrefix(lower, "urn:btmh:"):
			// Multihash: 0x12 (sha2-256), 0x20 (32 bytes), then the digest.
			h := lower[len("urn:btmh:"):]
			if len(h) == 68 && strings.HasPrefix(h, "1220") {
				if _, err := hex.DecodeString(h); err == nil {
					out.V2 = h[4:]
				}
			}
		}
	}
	out.ID = idFor(out.V1, out.V2)
	if out.ID == "" {
		return nil, errors.New("the magnet link has no valid xt=urn:btih: or xt=urn:btmh: info hash")
	}
	return out, nil
}

// File is one file of a torrent built with Build.
type File struct {
	Path []string
	Data []byte
}

// Build creates a v1 .torrent file. A single file with a one-element path
// produces a single-file torrent named after it; anything else produces a
// multi-file torrent whose root folder is name. No trackers are added
// unless given, so the result never causes an announce to a real tracker.
func Build(name string, files []File, pieceLength int, trackers []string, private bool) ([]byte, error) {
	if pieceLength <= 0 {
		pieceLength = 16 * 1024
	}
	var all []byte
	for _, f := range files {
		all = append(all, f.Data...)
	}
	var pieces []byte
	for off := 0; off < len(all); off += pieceLength {
		end := off + pieceLength
		if end > len(all) {
			end = len(all)
		}
		sum := sha1.Sum(all[off:end]) //nolint:gosec
		pieces = append(pieces, sum[:]...)
	}
	info := map[string]any{
		"name":         name,
		"piece length": pieceLength,
		"pieces":       pieces,
	}
	if private {
		info["private"] = 1
	}
	if len(files) == 1 && len(files[0].Path) == 1 {
		info["length"] = len(files[0].Data)
	} else {
		list := make([]any, 0, len(files))
		for _, f := range files {
			path := make([]any, len(f.Path))
			for i, p := range f.Path {
				path[i] = p
			}
			list = append(list, map[string]any{"length": len(f.Data), "path": path})
		}
		info["files"] = list
	}
	meta := map[string]any{"info": info, "created by": "qbt-ai test builder"}
	if len(trackers) > 0 {
		meta["announce"] = trackers[0]
		tiers := make([]any, 0, len(trackers))
		for _, t := range trackers {
			tiers = append(tiers, []any{t})
		}
		meta["announce-list"] = tiers
	}
	return Encode(meta)
}
