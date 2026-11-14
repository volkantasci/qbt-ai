package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
)

// The --human renderer is deliberately generic: it works on the same JSON
// document an agent would get, so the two outputs cannot disagree. Top-level
// scalars print as "key: value" lines and each array of objects prints as a
// table.

type field struct {
	key string
	val any // string, json.Number, bool, nil, []any, []field (object)
}

// orderedDecode parses JSON keeping object key order.
func orderedDecode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return decodeValue(dec)
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			var obj []field
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				obj = append(obj, field{keyTok.(string), v})
			}
			_, err := dec.Token()
			return obj, err
		case '[':
			arr := []any{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			_, err := dec.Token()
			return arr, err
		}
	}
	return tok, nil
}

func renderHuman(w io.Writer, doc any, columns []string) {
	data, err := json.Marshal(doc)
	if err != nil {
		fmt.Fprintf(w, "%v\n", doc)
		return
	}
	v, err := orderedDecode(data)
	if err != nil {
		_, _ = w.Write(append(data, '\n'))
		return
	}
	obj, ok := v.([]field)
	if !ok {
		fmt.Fprintln(w, formatScalar("", v))
		return
	}
	renderObject(w, obj, columns, "")
}

func renderHumanDetails(w io.Writer, details map[string]any) {
	data, err := json.Marshal(details)
	if err != nil {
		return
	}
	v, err := orderedDecode(data)
	if err != nil {
		return
	}
	if obj, ok := v.([]field); ok {
		renderObject(w, obj, nil, "")
	}
}

func renderObject(w io.Writer, obj []field, columns []string, indent string) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	var tables, nested []field
	for _, f := range obj {
		switch val := f.val.(type) {
		case []any:
			if isObjectList(val) {
				tables = append(tables, f)
				continue
			}
			parts := make([]string, len(val))
			for i, item := range val {
				parts[i] = formatScalar(f.key, item)
			}
			fmt.Fprintf(tw, "%s%s:\t%s\n", indent, f.key, strings.Join(parts, ", "))
		case []field:
			nested = append(nested, f)
		default:
			fmt.Fprintf(tw, "%s%s:\t%s\n", indent, f.key, formatScalar(f.key, val))
		}
	}
	_ = tw.Flush()
	for _, f := range nested {
		fmt.Fprintf(w, "%s%s:\n", indent, f.key)
		renderObject(w, f.val.([]field), nil, indent+"  ")
	}
	for _, f := range tables {
		rows := f.val.([]any)
		fmt.Fprintf(w, "\n%s%s (%d):\n", indent, f.key, len(rows))
		renderTable(w, rows, columns, indent)
	}
}

func isObjectList(arr []any) bool {
	if len(arr) == 0 {
		return false
	}
	for _, item := range arr {
		if _, ok := item.([]field); !ok {
			return false
		}
	}
	return true
}

func renderTable(w io.Writer, rows []any, columns []string, indent string) {
	// Column order: the requested columns that exist, else the keys of the
	// first row whose values are scalars.
	var cols []string
	first := rows[0].([]field)
	present := map[string]bool{}
	for _, f := range first {
		present[f.key] = true
	}
	for _, c := range columns {
		if present[c] {
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		for _, f := range first {
			switch f.val.(type) {
			case []field:
				continue
			}
			cols = append(cols, f.key)
		}
		const maxCols = 9
		if len(cols) > maxCols {
			cols = cols[:maxCols]
		}
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, indent+strings.ToUpper(strings.Join(cols, "\t")))
	for _, r := range rows {
		vals := map[string]any{}
		for _, f := range r.([]field) {
			vals[f.key] = f.val
		}
		cells := make([]string, len(cols))
		for i, c := range cols {
			cells[i] = truncateCell(formatScalar(c, vals[c]))
		}
		fmt.Fprintln(tw, indent+strings.Join(cells, "\t"))
	}
	_ = tw.Flush()
}

func truncateCell(s string) string {
	const max = 60
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// byteFields are the field names whose integer values are byte counts.
var byteFields = map[string]bool{
	"size": true, "total_size": true, "downloaded": true, "uploaded": true,
	"downloaded_session": true, "uploaded_session": true, "amount_left": true,
	"completed": true, "free_space": true, "total_wasted": true, "piece_size": true,
	"alltime_downloaded": true, "alltime_uploaded": true, "session_downloaded": true,
	"session_uploaded": true, "session_wasted": true, "bytes": true,
}

func formatScalar(key string, v any) string {
	switch val := v.(type) {
	case nil:
		return "-"
	case string:
		return val
	case bool:
		if val {
			return "yes"
		}
		return "no"
	case json.Number:
		if i, err := val.Int64(); err == nil {
			switch {
			case byteFields[key]:
				return humanBytes(i)
			case strings.HasSuffix(key, "_speed") || strings.HasSuffix(key, "_limit") && !strings.Contains(key, "ratio") && !strings.Contains(key, "time") && !strings.Contains(key, "connections"):
				return humanBytes(i) + "/s"
			case key == "progress":
				return fmt.Sprintf("%.1f%%", float64(i)*100)
			case strings.HasSuffix(key, "_seconds"):
				return humanDuration(i)
			}
			return val.String()
		}
		if f, err := val.Float64(); err == nil {
			if key == "progress" {
				return fmt.Sprintf("%.1f%%", f*100)
			}
			return fmt.Sprintf("%.3g", f)
		}
		return val.String()
	case []any:
		parts := make([]string, len(val))
		for i, item := range val {
			parts[i] = formatScalar(key, item)
		}
		return strings.Join(parts, ", ")
	case []field:
		keys := make([]string, 0, len(val))
		for _, f := range val {
			keys = append(keys, f.key+"="+formatScalar(f.key, f.val))
		}
		sort.Strings(keys)
		return strings.Join(keys, " ")
	default:
		return fmt.Sprint(val)
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func humanDuration(s int64) string {
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	case s < 86400:
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	default:
		return fmt.Sprintf("%dd%02dh", s/86400, s%86400/3600)
	}
}
