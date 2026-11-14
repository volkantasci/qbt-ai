// Package qbt is a thin client for the qBittorrent WebUI API (v2). It speaks
// HTTP, classifies failures into output error codes, and returns the server's
// JSON either raw or decoded into types that mirror the API. It does not
// reshape data; that is the job of package model.
package qbt

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/volkantasci/qbt-ai/internal/output"
)

// Options configures a Client.
type Options struct {
	BaseURL   string
	APIKey    string
	Username  string
	Password  string
	Timeout   time.Duration
	Insecure  bool
	UserAgent string
	// Logf receives one line per request when set. It is never given
	// credentials, request bodies, or response bodies.
	Logf func(format string, args ...any)
}

// Client talks to one qBittorrent instance.
type Client struct {
	opts     Options
	http     *http.Client
	loggedIn bool
	version  *Version
}

// Upload is one file part of a multipart request.
type Upload struct {
	Field    string
	Filename string
	Data     []byte
}

// New creates a client. No request is made until the first call.
func New(opts Options) *Client {
	jar, _ := cookiejar.New(nil)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if opts.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit --insecure
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.UserAgent == "" {
		opts.UserAgent = "qbt-ai"
	}
	opts.BaseURL = strings.TrimRight(opts.BaseURL, "/")
	return &Client{
		opts: opts,
		http: &http.Client{
			Jar:       jar,
			Transport: transport,
			Timeout:   opts.Timeout,
			// Following a redirect would resend credentials to another
			// location; a redirect from the API means the URL is wrong.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// AuthMethod reports how the client authenticates: api_key, password, or none.
func (c *Client) AuthMethod() string {
	switch {
	case c.opts.APIKey != "":
		return "api_key"
	case c.opts.Username != "":
		return "password"
	default:
		return "none"
	}
}

// BaseURL returns the WebUI base URL.
func (c *Client) BaseURL() string { return c.opts.BaseURL }

func (c *Client) endpointURL(endpoint string) string {
	return c.opts.BaseURL + "/api/v2/" + endpoint
}

func (c *Client) logf(format string, args ...any) {
	if c.opts.Logf != nil {
		c.opts.Logf(format, args...)
	}
}

// Get performs a GET request and returns the response body.
func (c *Client) Get(ctx context.Context, endpoint string, query url.Values) ([]byte, error) {
	return c.call(ctx, http.MethodGet, endpoint, query, nil, "")
}

// Post performs a form-encoded POST request and returns the response body.
func (c *Client) Post(ctx context.Context, endpoint string, form url.Values) ([]byte, error) {
	if form == nil {
		form = url.Values{}
	}
	return c.call(ctx, http.MethodPost, endpoint, nil, []byte(form.Encode()), "application/x-www-form-urlencoded")
}

// PostMultipart performs a multipart POST request with optional file parts.
func (c *Client) PostMultipart(ctx context.Context, endpoint string, fields url.Values, files []Upload) ([]byte, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for key, vals := range fields {
		for _, v := range vals {
			if err := w.WriteField(key, v); err != nil {
				return nil, output.Errorf(output.CodeInternal, "building multipart request: %v", err)
			}
		}
	}
	for _, f := range files {
		part, err := w.CreateFormFile(f.Field, f.Filename)
		if err != nil {
			return nil, output.Errorf(output.CodeInternal, "building multipart request: %v", err)
		}
		if _, err := part.Write(f.Data); err != nil {
			return nil, output.Errorf(output.CodeInternal, "building multipart request: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, output.Errorf(output.CodeInternal, "building multipart request: %v", err)
	}
	return c.call(ctx, http.MethodPost, endpoint, nil, buf.Bytes(), w.FormDataContentType())
}

// GetJSON performs a GET request and decodes the JSON response into out.
func (c *Client) GetJSON(ctx context.Context, endpoint string, query url.Values, out any) error {
	body, err := c.Get(ctx, endpoint, query)
	if err != nil {
		return err
	}
	return decode(endpoint, body, out)
}

// PostJSON performs a form POST and decodes the JSON response into out.
func (c *Client) PostJSON(ctx context.Context, endpoint string, form url.Values, out any) error {
	body, err := c.Post(ctx, endpoint, form)
	if err != nil {
		return err
	}
	return decode(endpoint, body, out)
}

func decode(endpoint string, body []byte, out any) error {
	if err := json.Unmarshal(body, out); err != nil {
		return output.Errorf(output.CodeAPIError, "%s returned a response that is not the expected JSON: %v", endpoint, err).
			WithDetail("endpoint", endpoint).
			WithHint("The URL may point at something that is not a qBittorrent 5.x WebUI. Check it with `qbt-ai status`.")
	}
	return nil
}

func (c *Client) call(ctx context.Context, method, endpoint string, query url.Values, body []byte, contentType string) ([]byte, error) {
	if err := c.ensureLogin(ctx); err != nil {
		return nil, err
	}
	status, data, err := c.do(ctx, method, endpoint, query, body, contentType)
	if err != nil {
		return nil, err
	}
	if status >= 200 && status < 300 {
		return data, nil
	}
	return nil, c.classify(endpoint, status, data)
}

// do sends one request and returns the status and body. It only fails for
// transport-level problems.
func (c *Client) do(ctx context.Context, method, endpoint string, query url.Values, body []byte, contentType string) (int, []byte, error) {
	u := c.endpointURL(endpoint)
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return 0, nil, output.Errorf(output.CodeInternal, "building request for %s: %v", endpoint, err)
	}
	c.setHeaders(req, contentType)

	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		c.logf("%s %s -> transport error after %s", method, endpoint, time.Since(start).Round(time.Millisecond))
		return 0, nil, c.transportError(endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, c.transportError(endpoint, err)
	}
	c.logf("%s %s -> %d (%s, %d bytes)", method, endpoint, resp.StatusCode, time.Since(start).Round(time.Millisecond), len(data))
	return resp.StatusCode, data, nil
}

func (c *Client) setHeaders(req *http.Request, contentType string) {
	req.Header.Set("User-Agent", c.opts.UserAgent)
	// qBittorrent's CSRF protection compares Referer/Origin with the host.
	req.Header.Set("Referer", c.opts.BaseURL)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.opts.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.opts.APIKey)
	}
}

// Download streams the response body of a GET request into w and returns
// the number of bytes written.
func (c *Client) Download(ctx context.Context, endpoint string, query url.Values, w io.Writer) (int64, error) {
	if err := c.ensureLogin(ctx); err != nil {
		return 0, err
	}
	u := c.endpointURL(endpoint)
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, output.Errorf(output.CodeInternal, "building request for %s: %v", endpoint, err)
	}
	c.setHeaders(req, "")
	// File content can be large: the per-request timeout must not cut the
	// transfer short, so this request relies on the context alone.
	streaming := *c.http
	streaming.Timeout = 0
	resp, err := streaming.Do(req)
	if err != nil {
		return 0, c.transportError(endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return 0, c.classify(endpoint, resp.StatusCode, data)
	}
	n, err := io.Copy(w, resp.Body)
	if err != nil {
		return n, c.transportError(endpoint, err)
	}
	c.logf("GET %s -> %d (%d bytes streamed)", endpoint, resp.StatusCode, n)
	return n, nil
}

func (c *Client) ensureLogin(ctx context.Context) error {
	if c.opts.APIKey != "" || c.opts.Username == "" || c.loggedIn {
		return nil
	}
	form := url.Values{"username": {c.opts.Username}, "password": {c.opts.Password}}
	status, data, err := c.do(ctx, http.MethodPost, "auth/login", nil, []byte(form.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(data))
	switch {
	case status >= 200 && status < 300 && text != "Fails.":
		// 5.3 answers 204; older releases answer 200 "Ok.".
		c.loggedIn = true
		return nil
	case status == http.StatusForbidden:
		return output.Errorf(output.CodeForbidden, "qBittorrent refused the login: %s", orDefault(text, "forbidden")).
			WithDetail("endpoint", "auth/login").WithDetail("http_status", status).
			WithHint("This address is probably banned after repeated failed logins. Wait for the ban to expire (WebUI setting, default 1 hour) or restart qBittorrent, then use correct credentials.")
	case status == http.StatusUnauthorized, text == "Fails.":
		return output.Errorf(output.CodeAuthFailed, "qBittorrent rejected the username or password").
			WithDetail("auth_method", "password").WithDetail("username", c.opts.Username).
			WithHint("Do not retry with guesses: repeated failures get this address banned. Ask the user for the correct credentials, or check `qbt-ai config show`.")
	default:
		return c.classify("auth/login", status, data)
	}
}

// Close ends a password session. API-key clients have nothing to close.
func (c *Client) Close(ctx context.Context) {
	if !c.loggedIn {
		return
	}
	c.loggedIn = false
	// Best effort: an abandoned session simply expires on the server.
	_, _, _ = c.do(ctx, http.MethodPost, "auth/logout", nil, []byte{}, "application/x-www-form-urlencoded")
}

func (c *Client) transportError(endpoint string, err error) error {
	e := output.Errorf(output.CodeUnreachable, "cannot reach qBittorrent at %s: %s", c.opts.BaseURL, describeNetErr(err)).
		WithDetail("url", c.opts.BaseURL).WithDetail("endpoint", endpoint)
	var certErr *tls.CertificateVerificationError
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return e.WithHint("The request timed out after %s. Check the address and that qBittorrent is running; raise --timeout if the server is slow.", c.opts.Timeout)
	case errors.As(err, &certErr):
		return e.WithHint("The TLS certificate is not trusted. Fix the certificate, or pass --insecure if the user accepts skipping verification.")
	case errors.As(err, &dnsErr):
		return e.WithHint("The host name does not resolve. Check the URL with `qbt-ai config show`.")
	default:
		return e.WithHint("Check that qBittorrent is running and that the WebUI is enabled on this address and port (`qbt-ai config show` prints the URL in use).")
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func describeNetErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		// url.Error embeds the full URL; the caller already names it.
		return ue.Err.Error()
	}
	return err.Error()
}

// classify turns a non-2xx response into an output error.
func (c *Client) classify(endpoint string, status int, body []byte) error {
	text := strings.TrimSpace(string(body))
	if len(text) > 500 {
		text = text[:500]
	}
	mk := func(code output.Code, format string, args ...any) *output.Error {
		e := output.Errorf(code, format, args...).
			WithDetail("endpoint", endpoint).WithDetail("http_status", status)
		if text != "" {
			e = e.WithDetail("server_message", text)
		}
		return e
	}
	generic := text == "" || text == http.StatusText(status)

	switch status {
	case http.StatusBadRequest:
		return mk(output.CodeInvalidArgument, "qBittorrent rejected the request to %s: %s", endpoint, orDefault(text, "bad request")).
			WithHint("Check the argument values against `qbt-ai schema`.")
	case http.StatusUnauthorized:
		return mk(output.CodeAuthFailed, "qBittorrent rejected the credentials").
			WithHint("Ask the user for correct credentials. Do not retry in a loop: repeated failures get this address banned.")
	case http.StatusForbidden:
		switch {
		case strings.Contains(strings.ToLower(text), "banned"):
			return mk(output.CodeForbidden, "qBittorrent has banned this address: %s", text).
				WithHint("Wait for the ban to expire or restart qBittorrent, then use correct credentials.")
		case !generic:
			return mk(output.CodeForbidden, "qBittorrent refused the request to %s: %s", endpoint, text).
				WithHint("The server does not allow this path or operation. Choose a location qBittorrent can write to.")
		case c.opts.APIKey != "":
			return mk(output.CodeAuthFailed, "qBittorrent rejected the API key").
				WithDetail("auth_method", "api_key").
				WithHint("The API key is wrong, was rotated, or API keys are unavailable (needs qBittorrent 5.2+). Ask the user for the current key from WebUI > Options > WebUI; do not retry in a loop.")
		case c.opts.Username == "":
			return mk(output.CodeConfigError, "qBittorrent requires authentication but no credentials are configured").
				WithHint("Set QBT_AI_API_KEY (preferred) or QBT_AI_USERNAME and QBT_AI_PASSWORD, or store them with `qbt-ai config set`. Ask the user for them; do not guess.")
		default:
			return mk(output.CodeAuthFailed, "qBittorrent refused the session").
				WithHint("The login was accepted but the request was refused. Re-run the command; if it persists, check the WebUI authentication settings.")
		}
	case http.StatusNotFound:
		if strings.Contains(text, "Endpoint does not exist") {
			return mk(output.CodeUnsupported, "this qBittorrent version has no %s endpoint", endpoint).
				WithHint("Run `qbt-ai status` to see the server version and `qbt-ai schema` for the version each command needs.")
		}
		return mk(output.CodeNotFound, "qBittorrent found nothing for the request to %s%s", endpoint, suffix(text, generic))
	case http.StatusConflict:
		return mk(output.CodeConflict, "qBittorrent reported a conflict on %s%s", endpoint, suffix(text, generic))
	case http.StatusUnsupportedMediaType:
		return mk(output.CodeInvalidArgument, "qBittorrent could not parse the uploaded data: %s", orDefault(text, "unsupported media type")).
			WithHint("Check that the file is a valid .torrent file.")
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return mk(output.CodeUnreachable, "the server at %s redirected the API request", c.opts.BaseURL).
			WithHint("The URL probably needs https:// or a different base path. Use the address the WebUI is served from.")
	default:
		return mk(output.CodeAPIError, "qBittorrent answered %s with HTTP %d%s", endpoint, status, suffix(text, generic)).
			WithHint("Retry once. If it persists, check the qBittorrent log with `qbt-ai log main --levels warning,critical`.")
	}
}

func suffix(text string, generic bool) string {
	if generic {
		return ""
	}
	return ": " + text
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// Version is a qBittorrent application version.
type Version struct {
	Major, Minor, Patch int
	Raw                 string
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// AtLeast reports whether v is the given version or newer.
func (v Version) AtLeast(o Version) bool {
	if v.Major != o.Major {
		return v.Major > o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor > o.Minor
	}
	return v.Patch >= o.Patch
}

var versionRE = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// ParseVersion parses strings such as "v5.3.0", "5.2.0beta1", or "5.0".
func ParseVersion(s string) (Version, error) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("unrecognized version %q", s)
	}
	v := Version{Raw: strings.TrimSpace(s)}
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	if m[3] != "" {
		v.Patch, _ = strconv.Atoi(m[3])
	}
	return v, nil
}

// MustVersion parses a version literal and panics on a malformed one.
func MustVersion(s string) Version {
	v, err := ParseVersion(s)
	if err != nil {
		panic(err)
	}
	return v
}

// ServerVersion returns the qBittorrent application version, fetching it once
// per client.
func (c *Client) ServerVersion(ctx context.Context) (Version, error) {
	if c.version != nil {
		return *c.version, nil
	}
	body, err := c.Get(ctx, "app/version", nil)
	if err != nil {
		return Version{}, err
	}
	v, err := ParseVersion(string(body))
	if err != nil {
		return Version{}, output.Errorf(output.CodeAPIError, "app/version returned %q, which is not a version", truncate(string(body), 80)).
			WithHint("The URL may point at something that is not qBittorrent. Check it with `qbt-ai config show`.")
	}
	c.version = &v
	return v, nil
}

// Require fails with `unsupported` unless the server is at least min.
// feature names what needs it, for example "`torrent set --comment`".
func (c *Client) Require(ctx context.Context, min, feature string) error {
	v, err := c.ServerVersion(ctx)
	if err != nil {
		return err
	}
	if v.AtLeast(MustVersion(min)) {
		return nil
	}
	return output.Errorf(output.CodeUnsupported, "%s needs qBittorrent %s or later; this server runs %s", feature, min, v).
		WithDetail("required_version", min).WithDetail("server_version", v.String()).
		WithHint("Tell the user the server must be upgraded to qBittorrent %s for this, or use a command that works on %s (see `min_version` in `qbt-ai schema`).", min, v)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
