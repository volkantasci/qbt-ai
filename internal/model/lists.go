package model

import (
	"bytes"
	"encoding/json"
)

// TorrentList is the output of `torrent list`.
type TorrentList struct {
	Total    int       `json:"total" desc:"Torrents matching the selectors, before --offset and --limit."`
	Offset   int       `json:"offset"`
	Limit    *int      `json:"limit" desc:"Page size that was applied; null means no limit."`
	Count    int       `json:"count" desc:"Torrents in this document. More pages exist when offset + count < total."`
	Torrents []Torrent `json:"torrents"`
}

// ProjectedTorrentList is TorrentList when --fields is used: each torrent
// carries only the requested fields, in the requested order.
type ProjectedTorrentList struct {
	Total    int       `json:"total"`
	Offset   int       `json:"offset"`
	Limit    *int      `json:"limit"`
	Count    int       `json:"count"`
	Torrents []Ordered `json:"torrents"`
}

// Ordered is a JSON object that keeps its key order.
type Ordered struct {
	Keys   []string
	Values map[string]json.RawMessage
}

// MarshalJSON writes the keys in order.
func (o Ordered) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range o.Keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(o.Values[k])
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// Project keeps only the named fields of v, which must marshal to a JSON
// object. Field names must already be validated.
func Project(v any, fields []string) (Ordered, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return Ordered{}, err
	}
	all := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &all); err != nil {
		return Ordered{}, err
	}
	out := Ordered{Values: map[string]json.RawMessage{}}
	for _, f := range fields {
		if val, ok := all[f]; ok {
			out.Keys = append(out.Keys, f)
			out.Values[f] = val
		}
	}
	return out, nil
}

// TorrentCount is the output of `torrent count`.
type TorrentCount struct {
	Count int `json:"count"`
}

// TorrentDetails is the output of `torrent show`.
type TorrentDetails struct {
	Count    int             `json:"count"`
	Torrents []TorrentDetail `json:"torrents"`
}
