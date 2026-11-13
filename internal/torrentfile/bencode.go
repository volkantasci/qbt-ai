// Package torrentfile reads just enough of the BitTorrent metainfo format to
// compute info hashes locally, and builds small .torrent files for tests.
// Knowing the hash before the server answers lets `torrent add` always
// return it, on every qBittorrent version.
package torrentfile

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

// Encode serializes a value as bencode. Supported types: string, []byte,
// int, int64, []any, map[string]any.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := encode(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encode(buf *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case string:
		buf.WriteString(strconv.Itoa(len(t)))
		buf.WriteByte(':')
		buf.WriteString(t)
	case []byte:
		buf.WriteString(strconv.Itoa(len(t)))
		buf.WriteByte(':')
		buf.Write(t)
	case int:
		fmt.Fprintf(buf, "i%de", t)
	case int64:
		fmt.Fprintf(buf, "i%de", t)
	case []any:
		buf.WriteByte('l')
		for _, item := range t {
			if err := encode(buf, item); err != nil {
				return err
			}
		}
		buf.WriteByte('e')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys) // bencode requires sorted keys
		buf.WriteByte('d')
		for _, k := range keys {
			_ = encode(buf, k)
			if err := encode(buf, t[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('e')
	default:
		return fmt.Errorf("bencode: unsupported type %T", v)
	}
	return nil
}

var errMalformed = errors.New("malformed bencode")

// span is the byte range of one bencoded value.
type span struct{ start, end int }

// skip returns the end offset of the value that starts at pos.
func skip(data []byte, pos int, depth int) (int, error) {
	if pos >= len(data) || depth > 64 {
		return 0, errMalformed
	}
	switch c := data[pos]; {
	case c == 'i':
		end := bytes.IndexByte(data[pos:], 'e')
		if end < 2 {
			return 0, errMalformed
		}
		return pos + end + 1, nil
	case c == 'l' || c == 'd':
		p := pos + 1
		for {
			if p >= len(data) {
				return 0, errMalformed
			}
			if data[p] == 'e' {
				return p + 1, nil
			}
			next, err := skip(data, p, depth+1)
			if err != nil {
				return 0, err
			}
			p = next
		}
	case c >= '0' && c <= '9':
		_, end, err := readString(data, pos)
		return end, err
	default:
		return 0, errMalformed
	}
}

func readString(data []byte, pos int) (string, int, error) {
	colon := bytes.IndexByte(data[pos:], ':')
	if colon < 1 {
		return "", 0, errMalformed
	}
	n, err := strconv.Atoi(string(data[pos : pos+colon]))
	if err != nil || n < 0 {
		return "", 0, errMalformed
	}
	start := pos + colon + 1
	if start+n > len(data) || start+n < start {
		return "", 0, errMalformed
	}
	return string(data[start : start+n]), start + n, nil
}

// dictEntries returns the raw byte span of each value in the dictionary that
// starts at pos.
func dictEntries(data []byte, pos int) (map[string]span, error) {
	if pos >= len(data) || data[pos] != 'd' {
		return nil, errMalformed
	}
	out := map[string]span{}
	p := pos + 1
	for {
		if p >= len(data) {
			return nil, errMalformed
		}
		if data[p] == 'e' {
			return out, nil
		}
		key, next, err := readString(data, p)
		if err != nil {
			return nil, err
		}
		end, err := skip(data, next, 0)
		if err != nil {
			return nil, err
		}
		out[key] = span{next, end}
		p = end
	}
}
