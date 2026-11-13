package qbt_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

func wantCode(t *testing.T, err error, code output.Code) *output.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("want %s error, got nil", code)
	}
	e := output.AsError(err)
	if e.Code != code {
		t.Fatalf("want %s, got %s: %s", code, e.Code, e.Message)
	}
	if e.Hint == "" {
		t.Errorf("%s error has no hint", code)
	}
	return e
}

func TestAPIKeyIsSentAsBearerAndNoLoginHappens(t *testing.T) {
	srv := qbttest.New()
	defer srv.Close()
	c := qbt.New(qbt.Options{BaseURL: srv.URL, APIKey: srv.APIKey})
	v, err := c.ServerVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "5.3.0" {
		t.Errorf("version = %s", v)
	}
	if n := len(srv.Calls("auth/login")); n != 0 {
		t.Errorf("an API-key client must not log in, saw %d login calls", n)
	}
	c.Close(context.Background())
	if n := len(srv.Calls("auth/logout")); n != 0 {
		t.Errorf("an API-key client has no session to close, saw %d logout calls", n)
	}
}

func TestPasswordLoginOnceThenLogout(t *testing.T) {
	srv := qbttest.New()
	defer srv.Close()
	srv.APIKey, srv.Username, srv.Password = "", "admin", "secret"
	c := qbt.New(qbt.Options{BaseURL: srv.URL, Username: "admin", Password: "secret"})
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := c.TorrentCount(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(srv.Calls("auth/login")); n != 1 {
		t.Errorf("want exactly one login for three requests, saw %d", n)
	}
	if srv.Sessions() != 1 {
		t.Errorf("want one open session, have %d", srv.Sessions())
	}
	c.Close(ctx)
	if srv.Sessions() != 0 {
		t.Errorf("Close must end the session, %d still open", srv.Sessions())
	}
}

func TestWrongPasswordIsAuthFailedAndDoesNotLeak(t *testing.T) {
	srv := qbttest.New()
	defer srv.Close()
	srv.APIKey, srv.Username, srv.Password = "", "admin", "secret"
	c := qbt.New(qbt.Options{BaseURL: srv.URL, Username: "admin", Password: "hunter2-wrong"})
	_, err := c.TorrentCount(context.Background())
	e := wantCode(t, err, output.CodeAuthFailed)
	var buf bytes.Buffer
	output.WriteError(&buf, e)
	if strings.Contains(buf.String(), "hunter2-wrong") {
		t.Errorf("the password leaked into the error document: %s", buf.String())
	}
	if n := len(srv.Calls("auth/login")); n != 1 {
		t.Errorf("a failed login must not be retried (ban risk), saw %d attempts", n)
	}
}

func TestOlderServerLoginResponses(t *testing.T) {
	// qBittorrent 5.0-5.2 answer 200 "Ok." / 200 "Fails." instead of 204 / 401.
	for body, wantErr := range map[string]bool{"Ok.": false, "Fails.": true} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/auth/login":
				w.Write([]byte(body))
			case "/api/v2/torrents/count":
				w.Write([]byte("7"))
			}
		}))
		c := qbt.New(qbt.Options{BaseURL: ts.URL, Username: "admin", Password: "x"})
		n, err := c.TorrentCount(context.Background())
		if wantErr {
			wantCode(t, err, output.CodeAuthFailed)
		} else if err != nil || n != 7 {
			t.Errorf("login %q: n=%d err=%v", body, n, err)
		}
		ts.Close()
	}
}

func TestBannedAddressIsForbidden(t *testing.T) {
	srv := qbttest.New()
	defer srv.Close()
	srv.APIKey, srv.Username, srv.Password, srv.Banned = "", "admin", "secret", true
	c := qbt.New(qbt.Options{BaseURL: srv.URL, Username: "admin", Password: "secret"})
	_, err := c.TorrentCount(context.Background())
	e := wantCode(t, err, output.CodeForbidden)
	if !strings.Contains(e.Hint, "ban") {
		t.Errorf("hint should explain the ban: %s", e.Hint)
	}
}

func TestWrongAPIKeyAndMissingCredentials(t *testing.T) {
	srv := qbttest.New()
	defer srv.Close()
	c := qbt.New(qbt.Options{BaseURL: srv.URL, APIKey: "qbt_wrong_value"})
	_, err := c.TorrentCount(context.Background())
	e := wantCode(t, err, output.CodeAuthFailed)
	var buf bytes.Buffer
	output.WriteError(&buf, e)
	if strings.Contains(buf.String(), "qbt_wrong_value") {
		t.Errorf("the API key leaked into the error document: %s", buf.String())
	}

	// No credentials at all is a configuration problem, not a failed login:
	// the fix is to configure something, not to ask for a different password.
	c = qbt.New(qbt.Options{BaseURL: srv.URL})
	_, err = c.TorrentCount(context.Background())
	wantCode(t, err, output.CodeConfigError)
}

func TestStatusClassification(t *testing.T) {
	cases := []struct {
		status int
		body   string
		code   output.Code
	}{
		{400, "Invalid value", output.CodeInvalidArgument},
		{401, "Unauthorized", output.CodeAuthFailed},
		{403, "Cannot write to directory", output.CodeForbidden},
		{404, "Not Found", output.CodeNotFound},
		{404, "Endpoint does not exist", output.CodeUnsupported},
		{409, "Conflict", output.CodeConflict},
		{409, "Category name is invalid", output.CodeConflict},
		{415, "Error: 'x' is not a valid torrent file.", output.CodeInvalidArgument},
		{500, "boom", output.CodeAPIError},
		{302, "", output.CodeUnreachable},
	}
	for _, tc := range cases {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tc.status == 302 {
				w.Header().Set("Location", "https://elsewhere.invalid/")
			}
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		}))
		c := qbt.New(qbt.Options{BaseURL: ts.URL, APIKey: "k"})
		_, err := c.Get(context.Background(), "torrents/properties", url.Values{"hash": {"x"}})
		e := wantCode(t, err, tc.code)
		if got := e.Details["http_status"]; got != tc.status {
			t.Errorf("%d %q: details.http_status = %v", tc.status, tc.body, got)
		}
		if e.Details["endpoint"] != "torrents/properties" {
			t.Errorf("%d: details.endpoint = %v", tc.status, e.Details["endpoint"])
		}
		ts.Close()
	}
}

func TestRedirectIsNotFollowedWithCredentials(t *testing.T) {
	var leaked bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = true
	}))
	defer other.Close()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/api/v2/app/version", http.StatusFound)
	}))
	defer ts.Close()
	c := qbt.New(qbt.Options{BaseURL: ts.URL, APIKey: "k"})
	_, err := c.Get(context.Background(), "app/version", nil)
	wantCode(t, err, output.CodeUnreachable)
	if leaked {
		t.Error("the client followed a redirect, which would send the API key to another host")
	}
}

func TestUnreachableAndTimeout(t *testing.T) {
	c := qbt.New(qbt.Options{BaseURL: "http://127.0.0.1:1", APIKey: "k", Timeout: time.Second})
	_, err := c.Get(context.Background(), "app/version", nil)
	e := wantCode(t, err, output.CodeUnreachable)
	if e.Details["url"] != "http://127.0.0.1:1" {
		t.Errorf("details.url = %v", e.Details["url"])
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer slow.Close()
	c = qbt.New(qbt.Options{BaseURL: slow.URL, APIKey: "k", Timeout: 100 * time.Millisecond})
	_, err = c.Get(context.Background(), "app/version", nil)
	e = wantCode(t, err, output.CodeUnreachable)
	if !strings.Contains(e.Hint, "timed out") {
		t.Errorf("hint should say the request timed out: %s", e.Hint)
	}
}

func TestNonQBittorrentServerIsAPIError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html>router login</html>"))
	}))
	defer ts.Close()
	c := qbt.New(qbt.Options{BaseURL: ts.URL, APIKey: "k"})
	_, err := c.Torrents(context.Background(), qbt.ListOptions{})
	wantCode(t, err, output.CodeAPIError)
	_, err = c.ServerVersion(context.Background())
	wantCode(t, err, output.CodeAPIError)
}

func TestLogNeverContainsCredentialsOrBodies(t *testing.T) {
	srv := qbttest.New()
	defer srv.Close()
	srv.APIKey, srv.Username, srv.Password = "", "admin", "s3cr3t-pw"
	var log bytes.Buffer
	c := qbt.New(qbt.Options{BaseURL: srv.URL, Username: "admin", Password: "s3cr3t-pw", Logf: func(f string, a ...any) {
		log.WriteString(strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(f, "%s", "?"), "%d", "?")))
		for _, x := range a {
			log.WriteString(" ")
			log.WriteString(strings.TrimSpace(toString(x)))
		}
		log.WriteString("\n")
	}})
	if _, err := c.Post(context.Background(), "app/setPreferences", url.Values{"json": {`{"proxy_password":"pr0xy-pw"}`}}); err == nil {
		// The fake has no handler for this yet in this test; either outcome
		// is fine, only the log matters.
		_ = err
	}
	c.Close(context.Background())
	for _, secret := range []string{"s3cr3t-pw", "pr0xy-pw"} {
		if strings.Contains(log.String(), secret) {
			t.Errorf("the request log contains %q:\n%s", secret, log.String())
		}
	}
	if !strings.Contains(log.String(), "auth/login") {
		t.Errorf("the log should still name the endpoints:\n%s", log.String())
	}
}

func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case interface{ String() string }:
		return x.String()
	default:
		return ""
	}
}

func TestVersionParsingAndRequire(t *testing.T) {
	for in, want := range map[string]string{"v5.3.0": "5.3.0", "5.2.0beta1": "5.2.0", "v5.0.5": "5.0.5", "5.1": "5.1.0", "v5.1.4.10": "5.1.4"} {
		v, err := qbt.ParseVersion(in)
		if err != nil || v.String() != want {
			t.Errorf("ParseVersion(%q) = %v, %v; want %s", in, v, err, want)
		}
	}
	if _, err := qbt.ParseVersion("nightly"); err == nil {
		t.Error("ParseVersion must reject text without a version")
	}
	if !qbt.MustVersion("5.10.0").AtLeast(qbt.MustVersion("5.9.9")) || qbt.MustVersion("5.2.9").AtLeast(qbt.MustVersion("5.3.0")) {
		t.Error("version comparison must be numeric, not lexical")
	}

	srv := qbttest.New()
	defer srv.Close()
	srv.AppVersion = "v5.0.5"
	c := qbt.New(qbt.Options{BaseURL: srv.URL, APIKey: srv.APIKey})
	if err := c.Require(context.Background(), "5.0.0", "x"); err != nil {
		t.Errorf("5.0.5 satisfies 5.0.0: %v", err)
	}
	e := wantCode(t, c.Require(context.Background(), "5.2.0", "`torrent set --comment`"), output.CodeUnsupported)
	if e.Details["required_version"] != "5.2.0" || e.Details["server_version"] != "5.0.5" {
		t.Errorf("details: %v", e.Details)
	}
	if n := len(srv.Calls("app/version")); n != 1 {
		t.Errorf("the version must be fetched once per client, saw %d requests", n)
	}
}
