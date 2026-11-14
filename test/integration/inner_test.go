//go:build integration

package integration

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

func TestTorrentFilesTrackersAndPeers(t *testing.T) {
	tor := newTorrent(t, uniq("inner"), true)
	q(t, "torrent", "add", tor.path).ok()
	q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()

	// Files.
	files := q(t, "torrent", "files", "list", tor.hash).ok()
	fl := files["files"].([]any)
	if files["count"].(float64) != 2 || fl[0].(map[string]any)["path"] != tor.name+"/first.bin" || fl[0].(map[string]any)["size"].(float64) != 64*1024 ||
		fl[1].(map[string]any)["path"] != tor.name+"/sub/second.bin" || fl[0].(map[string]any)["progress"].(float64) != 1 || fl[0].(map[string]any)["priority"] != "normal" {
		t.Errorf("files list: %v", files)
	}
	q(t, "torrent", "files", "list", tor.hash, "--index", "1").ok()
	q(t, "torrent", "files", "set-priority", tor.hash, "--index", "1", "--priority", "high").ok()
	eventually(t, "the new file priority to be reported", func() bool {
		return q(t, "torrent", "files", "list", tor.hash, "--index", "1").ok()["files"].([]any)[0].(map[string]any)["priority"] == "high"
	})
	q(t, "torrent", "files", "set-priority", tor.hash, "--all-files", "--priority", "normal").ok()
	q(t, "torrent", "files", "set-priority", tor.hash, "--index", "7", "--priority", "skip").fails("conflict", 9)

	if atLeast("5.3.0") {
		out := filepath.Join(t.TempDir(), "first.bin")
		dl := q(t, "torrent", "files", "download", tor.hash, "--file", "0", "--output", out).ok()
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, tor.files[0].Data) || int(dl["size"].(float64)) != len(got) {
			t.Errorf("the downloaded file differs from the torrent's content (%d bytes, want %d)", len(got), len(tor.files[0].Data))
		}
		q(t, "torrent", "files", "download", tor.hash, "--file", "9", "--output", filepath.Join(t.TempDir(), "x")).fails("conflict", 9)
	} else {
		q(t, "torrent", "files", "download", tor.hash, "--file", "0", "--output", filepath.Join(t.TempDir(), "x")).fails("unsupported", 13)
	}

	q(t, "torrent", "files", "rename", tor.hash, "--from", tor.name+"/first.bin", "--to", tor.name+"/renamed.bin").ok()
	eventually(t, "the renamed file to be listed", func() bool {
		return q(t, "torrent", "files", "list", tor.hash, "--index", "0").ok()["files"].([]any)[0].(map[string]any)["path"] == tor.name+"/renamed.bin"
	})
	q(t, "torrent", "files", "rename", tor.hash, "--from", tor.name+"/sub", "--to", tor.name+"/dir", "--folder").ok()
	eventually(t, "the renamed folder to be listed", func() bool {
		return q(t, "torrent", "files", "list", tor.hash, "--index", "1").ok()["files"].([]any)[0].(map[string]any)["path"] == tor.name+"/dir/second.bin"
	})
	q(t, "torrent", "files", "rename", tor.hash, "--from", tor.name+"/no-such-file", "--to", tor.name+"/x").fails("conflict", 9)

	// Trackers. The URLs use the reserved .invalid TLD, so nothing is ever
	// contacted.
	q(t, "torrent", "trackers", "add", tor.hash, "http://one.invalid/announce", "http://two.invalid/announce").ok()
	trackers := q(t, "torrent", "trackers", "list", tor.hash).ok()
	if trackers["count"].(float64) != 5 {
		t.Errorf("want DHT, PeX, LSD and two trackers: %v", trackers)
	}
	first := trackers["trackers"].([]any)[0].(map[string]any)
	if first["url"] != "** [DHT] **" || first["status"] != "disabled" || first["tier"] != nil {
		t.Errorf("DHT is off in the test instance and must read as disabled: %v", first)
	}
	q(t, "torrent", "trackers", "edit", tor.hash, "--url", "http://two.invalid/announce", "--new-url", "http://three.invalid/announce").ok()
	if atLeast("5.2.0") {
		q(t, "torrent", "trackers", "edit", tor.hash, "--url", "http://three.invalid/announce", "--tier", "4").ok()
		eventually(t, "the new tier to be reported", func() bool {
			for _, tr := range q(t, "torrent", "trackers", "list", tor.hash).ok()["trackers"].([]any) {
				if m := tr.(map[string]any); m["url"] == "http://three.invalid/announce" {
					return m["tier"] == 4.0
				}
			}
			return false
		})
	}
	q(t, "torrent", "trackers", "edit", tor.hash, "--url", "http://nope.invalid/announce", "--new-url", "http://x.invalid/a").fails("conflict", 9)
	q(t, "torrent", "trackers", "remove", tor.hash, "http://typo.invalid/announce").fails("not_found", 7)
	q(t, "torrent", "trackers", "remove", tor.hash, "http://one.invalid/announce", "http://three.invalid/announce").ok()
	if n := q(t, "torrent", "trackers", "list", tor.hash).ok()["count"].(float64); n != 3 {
		t.Errorf("%v trackers left, want only the 3 pseudo-trackers", n)
	}

	// Web seeds.
	q(t, "torrent", "webseeds", "list", tor.hash).ok()
	if atLeast("5.1.0") {
		q(t, "torrent", "webseeds", "add", tor.hash, "http://seed.invalid/with space/f.bin", "http://seed2.invalid/f.bin").ok()
		q(t, "torrent", "webseeds", "edit", tor.hash, "--url", "http://seed2.invalid/f.bin", "--new-url", "http://seed3.invalid/f.bin").ok()
		q(t, "torrent", "webseeds", "remove", tor.hash, "http://seed.invalid/with space/f.bin").ok()
		seeds := q(t, "torrent", "webseeds", "list", tor.hash).ok()["webseeds"].([]any)
		if len(seeds) != 1 || seeds[0].(map[string]any)["url"] != "http://seed3.invalid/f.bin" {
			t.Errorf("web seeds after add, edit, remove: %v", seeds)
		}
		q(t, "torrent", "webseeds", "remove", tor.hash, "http://seed3.invalid/f.bin").ok()
	} else {
		q(t, "torrent", "webseeds", "add", tor.hash, "http://seed.invalid/f.bin").fails("unsupported", 13)
	}

	// Peers and pieces.
	if peers := q(t, "torrent", "peers", "list", tor.hash).ok(); peers["count"].(float64) != 0 {
		t.Errorf("an isolated instance has no peers: %v", peers)
	}
	added := q(t, "torrent", "peers", "add", tor.hash, "--peer", "127.0.0.1:9").ok()
	if _, ok := added["params"].(map[string]any)["results"].(map[string]any)[tor.hash]; !ok {
		t.Errorf("peers add must report per-torrent results: %v", added)
	}
	pieces := q(t, "torrent", "pieces", tor.hash).ok()
	if pieces["pieces_num"].(float64) != 6 || pieces["have"].(float64) != 6 || pieces["missing"].(float64) != 0 || pieces["states"] != nil {
		t.Errorf("pieces: %v", pieces)
	}
	withArrays := q(t, "torrent", "pieces", tor.hash, "--states", "--hashes").ok()
	if got := strs(withArrays["states"]); len(got) != 6 || got[0] != "have" {
		t.Errorf("states: %v", withArrays["states"])
	}
	if hashes := strs(withArrays["hashes"]); len(hashes) != 6 || len(hashes[0]) != 40 {
		t.Errorf("hashes: %v", withArrays["hashes"])
	}
	if atLeast("5.2.0") {
		q(t, "torrent", "pieces", tor.hash, "--availability").ok()
	}
	if ssl := q(t, "torrent", "ssl", "get", tor.hash).ok(); ssl["certificate"] != nil || ssl["private_key"] != nil {
		t.Errorf("a normal torrent has no SSL parameters: %v", ssl)
	}
}

func TestMetadataCommands(t *testing.T) {
	needs(t, "5.2.0")
	tor := newTorrent(t, uniq("meta"), false)

	parsed := q(t, "torrent", "metadata", "parse", tor.path).ok()
	pt := parsed["torrents"].([]any)[0].(map[string]any)
	if pt["status"] != "ready" || pt["hash"] != tor.hash || pt["name"] != tor.name || pt["total_size"].(float64) != 96*1024 || len(pt["files"].([]any)) != 2 {
		t.Errorf("parsed metadata: %v", pt)
	}
	// Parsing must not add the torrent.
	q(t, "torrent", "show", tor.hash).fails("not_found", 7)

	// The server now has this metadata cached, so a fetch by hash is ready
	// without any peer.
	fetched := q(t, "torrent", "metadata", "fetch", tor.hash, "--timeout", "10").ok()
	if ft := fetched["torrents"].([]any)[0].(map[string]any); ft["status"] != "ready" || ft["name"] != tor.name {
		t.Errorf("fetched metadata: %v", ft)
	}
	out := filepath.Join(t.TempDir(), "saved.torrent")
	q(t, "torrent", "metadata", "save", tor.hash, "--output", out).ok()
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := torrentfile.Parse(data); err != nil || info.ID != tor.hash {
		t.Errorf("the saved file must be the same torrent: %v %v", info, err)
	}

	// A hash nobody has: pending, then a timeout.
	unknown := "magnet:?xt=urn:btih:00000000000000000000000000000000000000" + uniq("")[1:3]
	if p := q(t, "torrent", "metadata", "fetch", unknown).ok()["torrents"].([]any)[0].(map[string]any); p["status"] != "pending" || p["name"] != nil {
		t.Errorf("an unknown magnet must be pending: %v", p)
	}
	q(t, "torrent", "metadata", "fetch", unknown, "--timeout", "2").fails("timeout", 11)
	q(t, "torrent", "metadata", "save", unknown, "--output", filepath.Join(t.TempDir(), "n.torrent")).fails("conflict", 9)
	q(t, "torrent", "metadata", "fetch", "definitely not a source").fails("invalid_argument", 2)
}

func TestCategoriesAndTags(t *testing.T) {
	tor := newTorrent(t, uniq("org"), true)
	cat, cat2 := uniq("cat"), uniq("cat")
	tagA, tagB := uniq("tag"), uniq("tag")
	t.Cleanup(func() {
		q(t, "category", "remove", cat, "--yes")
		q(t, "category", "remove", cat2, "--yes")
		q(t, "tag", "delete", tagA, "--yes")
		q(t, "tag", "delete", tagB, "--yes")
	})

	q(t, "category", "create", cat, "--save-path", "/downloads/"+cat).ok()
	q(t, "category", "create", cat).fails("conflict", 9)
	q(t, "category", "create", "bad\\name").fails("conflict", 9)
	q(t, "category", "create", cat2).ok()
	q(t, "torrent", "add", tor.path, "--category", cat2, "--tags", tagA).ok()
	q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()

	find := func(name string) map[string]any {
		for _, c := range q(t, "category", "list").ok()["categories"].([]any) {
			if m := c.(map[string]any); m["name"] == name {
				return m
			}
		}
		return nil
	}
	if c := find(cat); c == nil || c["save_path"] != "/downloads/"+cat || c["torrent_count"].(float64) != 0 || c["download_path_mode"] != "default" {
		t.Errorf("category %s: %v", cat, c)
	}
	if c := find(cat2); c == nil || c["save_path"] != nil || c["torrent_count"].(float64) != 1 {
		t.Errorf("category %s: %v", cat2, c)
	}
	q(t, "category", "edit", cat, "--save-path", "/downloads/"+cat+"-new", "--download-path", "/downloads/incomplete").ok()
	if c := find(cat); c["save_path"] != "/downloads/"+cat+"-new" || c["download_path"] != "/downloads/incomplete" || c["download_path_mode"] != "custom" {
		t.Errorf("after edit: %v", c)
	}
	q(t, "category", "edit", cat, "--download-path-mode", "disabled").ok()
	if c := find(cat); c["download_path_mode"] != "disabled" || c["download_path"] != nil || c["save_path"] != "/downloads/"+cat+"-new" {
		t.Errorf("after disabling the download path: %v", c)
	}
	q(t, "category", "edit", cat+"-missing", "--save-path", "/x").fails("not_found", 7)

	// Moving a torrent between categories by selector.
	q(t, "torrent", "set", "--category", cat2, "--set-category", cat, "--yes").ok()
	if c := find(cat); c["torrent_count"].(float64) != 1 {
		t.Errorf("the torrent did not move to %s: %v", cat, c)
	}

	// Removing a category keeps its torrents.
	e := q(t, "category", "remove", cat).fails("confirmation_required", 10)
	if e["details"].(map[string]any)["params"].(map[string]any)["torrents_uncategorized"].(float64) != 1 {
		t.Errorf("confirmation details: %v", e["details"])
	}
	q(t, "category", "remove", cat, "--dry-run").ok()
	q(t, "category", "remove", cat, cat2, "--yes").ok()
	if find(cat) != nil || find(cat2) != nil {
		t.Error("the categories still exist")
	}
	if got := torrents(q(t, "torrent", "list", tor.hash).ok())[0]; got["category"] != "" {
		t.Errorf("the torrent must survive as uncategorized: %v", got["category"])
	}
	q(t, "category", "remove", cat, "--yes").fails("not_found", 7)

	// Tags.
	q(t, "tag", "create", tagB).ok()
	tagCount := func(name string) float64 {
		for _, tg := range q(t, "tag", "list").ok()["tags"].([]any) {
			if m := tg.(map[string]any); m["name"] == name {
				return m["torrent_count"].(float64)
			}
		}
		return -1
	}
	if tagCount(tagA) != 1 || tagCount(tagB) != 0 {
		t.Errorf("tag counts: %s=%v %s=%v", tagA, tagCount(tagA), tagB, tagCount(tagB))
	}
	q(t, "torrent", "tag", "add", "--tag", tagA, "--tags", tagB, "--yes").ok()
	if tagCount(tagB) != 1 {
		t.Errorf("%s should now be on one torrent", tagB)
	}
	q(t, "tag", "delete", tagA).fails("confirmation_required", 10)
	q(t, "tag", "delete", tagA, tagB, "--yes").ok()
	if tagCount(tagA) != -1 {
		t.Error("the tag still exists")
	}
	if tags := strs(torrents(q(t, "torrent", "list", tor.hash).ok())[0]["tags"]); len(tags) != 0 {
		t.Errorf("deleting a tag must take it off the torrents: %v", tags)
	}
	q(t, "tag", "delete", strings.ToUpper(tagA), "--yes").fails("not_found", 7)
}
