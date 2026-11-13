package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestExitCodesAreUniqueAndStable(t *testing.T) {
	// These numbers are part of the public contract. Changing one breaks
	// every script and agent that branches on the exit status.
	want := map[Code]int{
		CodeInternal: 1, CodeInvalidArgument: 2, CodeConfigError: 3, CodeUnreachable: 4,
		CodeAuthFailed: 5, CodeForbidden: 6, CodeNotFound: 7, CodeAmbiguousSelector: 8,
		CodeConflict: 9, CodeConfirmationRequired: 10, CodeTimeout: 11, CodeWaitFailed: 12,
		CodeUnsupported: 13, CodeAPIError: 14,
	}
	if len(Codes) != len(want) {
		t.Fatalf("Codes has %d entries, want %d", len(Codes), len(want))
	}
	for code, exit := range want {
		if got := ExitCode(code); got != exit {
			t.Errorf("ExitCode(%s) = %d, want %d", code, got, exit)
		}
	}
	if ExitCode("no_such_code") != 1 {
		t.Error("an unknown code must exit 1")
	}
}

func TestWriteErrorProducesOneDocumentWithHint(t *testing.T) {
	var buf bytes.Buffer
	exit := WriteError(&buf, Errorf(CodeNotFound, "no torrent matches %q", "abc").WithDetail("selector", "abc"))
	if exit != 7 {
		t.Errorf("exit = %d, want 7", exit)
	}
	if strings.Count(buf.String(), "\n") != 1 {
		t.Errorf("want exactly one line, got %q", buf.String())
	}
	var doc struct {
		Error struct {
			Code, Message, Hint string
			Details             map[string]any
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Error.Code != "not_found" || doc.Error.Message != `no torrent matches "abc"` {
		t.Errorf("unexpected error: %+v", doc.Error)
	}
	if doc.Error.Hint == "" {
		t.Error("an error without an explicit hint must fall back to the code's default action")
	}
	if doc.Error.Details["selector"] != "abc" {
		t.Errorf("details lost: %v", doc.Error.Details)
	}
}

func TestUnclassifiedErrorsBecomeInternal(t *testing.T) {
	var buf bytes.Buffer
	if exit := WriteError(&buf, errors.New("boom")); exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	if !strings.Contains(buf.String(), `"code":"internal"`) || !strings.Contains(buf.String(), "boom") {
		t.Errorf("unexpected document: %s", buf.String())
	}
}

func TestWriteJSONDoesNotEscapeHTML(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, map[string]string{"magnet": "magnet:?xt=urn:btih:abc&dn=a<b>"}); err != nil {
		t.Fatal(err)
	}
	if esc := "\\" + "u00"; strings.Contains(buf.String(), esc+"26") || strings.Contains(buf.String(), esc+"3c") {
		t.Errorf("magnet links must stay readable, got %s", buf.String())
	}
}

func TestWriteErrorSurvivesUnencodableDetails(t *testing.T) {
	var buf bytes.Buffer
	e := Errorf(CodeConflict, "x").WithDetail("bad", func() {})
	WriteError(&buf, e)
	var doc map[string]any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("stdout must stay valid JSON even when details cannot be encoded: %v\n%s", err, buf.String())
	}
}
