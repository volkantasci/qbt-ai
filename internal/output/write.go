package output

import (
	"bytes"
	"encoding/json"
	"io"
)

// ErrorDocument is the shape of every failure document.
type ErrorDocument struct {
	Error *Error `json:"error"`
}

// WriteJSON writes doc as a single compact JSON document followed by a
// newline. HTML escaping is off so that URLs and magnet links stay readable.
func WriteJSON(w io.Writer, doc any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// WriteError writes the failure document for err and returns its exit code.
func WriteError(w io.Writer, err error) int {
	e := AsError(err)
	if werr := WriteJSON(w, ErrorDocument{Error: e}); werr != nil {
		// Details held something that cannot be encoded; drop them rather
		// than emit a broken document.
		e.Details = nil
		_ = WriteJSON(w, ErrorDocument{Error: e})
	}
	return ExitCode(e.Code)
}
