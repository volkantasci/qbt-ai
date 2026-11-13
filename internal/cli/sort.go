package cli

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// sortTorrents orders torrents by an API field name. Sorting happens here
// rather than on the server so that --name filtering, --private, and
// pagination all see one consistent order, and so that `total` is known from
// a single request.
func sortTorrents(list []qbt.Torrent, key string, reverse bool) {
	type keyed struct {
		t qbt.Torrent
		n float64
		s string
		k int // 0: number, 1: string
	}
	rows := make([]keyed, len(list))
	for i, t := range list {
		rows[i].t = t
		raw, _ := json.Marshal(t)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		switch v := m[key].(type) {
		case float64:
			rows[i].n = v
		case bool:
			if v {
				rows[i].n = 1
			}
		case string:
			rows[i].s, rows[i].k = strings.ToLower(v), 1
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if reverse {
			a, b = b, a
		}
		if a.k != b.k {
			return a.k < b.k
		}
		if a.k == 1 {
			if a.s != b.s {
				return a.s < b.s
			}
		} else if a.n != b.n {
			return a.n < b.n
		}
		// Ties break on the hash so that pages are stable between calls.
		return a.t.Hash < b.t.Hash
	})
	for i := range rows {
		list[i] = rows[i].t
	}
}
