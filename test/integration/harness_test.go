//go:build integration

// Package integration runs the built qbt-ai binary against a real
// qbittorrent-nox instance in a container. Nothing outside the test is
// involved: torrents are generated from random bytes, DHT, PeX, LSD, and
// port forwarding are switched off, and no tracker is ever contacted.
//
// Run with:
//
//	go test -tags integration ./test/integration
//
// Environment:
//
//	QBT_AI_TEST_IMAGE    container image (default: qbittorrent-nox 5.3.0)
//	QBT_AI_TEST_RUNTIME  docker or podman (default: whichever works)
package integration

import (
	"bytes"
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/volkantasci/qbt-ai/internal/contract"
	"github.com/volkantasci/qbt-ai/internal/qbt"
	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

const (
	defaultImage = "docker.io/qbittorrentofficial/qbittorrent-nox:5.3.0-2"
	username     = "admin"
	password     = "integration-test-password"
)

// env is the shared test environment, created once in TestMain.
var env struct {
	runtime   string
	container string
	image     string
	url       string
	binary    string
	workDir   string
	downloads string // host path mounted at /downloads
	apiKey    string // empty on servers older than 5.2
	version   qbt.Version
	validator *contract.Validator
	paths     []string

	mu      sync.Mutex
	covered map[string]bool
}

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()
	if err := setup(); err != nil {
		fmt.Fprintln(os.Stderr, "integration setup failed:", err)
		teardown()
		return
	}
	code = m.Run()
	if code == 0 {
		code = reportCoverage()
	}
	teardown()
}

func repoRoot() string {
	dir, _ := os.Getwd()
	return filepath.Dir(filepath.Dir(dir))
}

func pickRuntime() (string, error) {
	if rt := os.Getenv("QBT_AI_TEST_RUNTIME"); rt != "" {
		return rt, nil
	}
	for _, rt := range []string{"docker", "podman"} {
		if exec.Command(rt, "info").Run() == nil {
			return rt, nil
		}
	}
	return "", fmt.Errorf("neither docker nor podman is usable; start one or set QBT_AI_TEST_RUNTIME")
}

func setup() error {
	env.covered = map[string]bool{}
	env.image = os.Getenv("QBT_AI_TEST_IMAGE")
	if env.image == "" {
		env.image = defaultImage
	}
	rt, err := pickRuntime()
	if err != nil {
		return err
	}
	env.runtime = rt

	work, err := os.MkdirTemp("", "qbt-ai-it-")
	if err != nil {
		return err
	}
	env.workDir = work
	// The container's user differs from ours (and is remapped under
	// rootless podman), so the mounted directories must be world-writable.
	confDir := filepath.Join(work, "config", "qBittorrent", "config")
	env.downloads = filepath.Join(work, "downloads")
	for _, d := range []string{confDir, env.downloads} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			return err
		}
	}
	for _, d := range []string{work, filepath.Join(work, "config"), filepath.Join(work, "config", "qBittorrent"), confDir, env.downloads} {
		if err := os.Chmod(d, 0o777); err != nil {
			return err
		}
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key, err := pbkdf2.Key(sha512.New, password, salt, 100000, 64)
	if err != nil {
		return err
	}
	conf := strings.Join([]string{
		"[LegalNotice]", "Accepted=true", "",
		"[BitTorrent]",
		`Session\DHTEnabled=false`, `Session\LSDEnabled=false`, `Session\PeXEnabled=false`,
		`Session\DefaultSavePath=/downloads`, `Session\QueueingSystemEnabled=true`, "",
		"[Network]", "PortForwardingEnabled=false", "",
		"[Preferences]",
		`WebUI\Username=` + username,
		fmt.Sprintf(`WebUI\Password_PBKDF2="@ByteArray(%s:%s)"`, base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(key)),
		`WebUI\LocalHostAuth=true`, `WebUI\HostHeaderValidation=false`, `WebUI\CSRFProtection=false`,
		`WebUI\MaxAuthenticationFailCount=1000`, "",
	}, "\n")
	if err := os.WriteFile(filepath.Join(confDir, "qBittorrent.conf"), []byte(conf), 0o666); err != nil {
		return err
	}
	_ = os.Chmod(filepath.Join(confDir, "qBittorrent.conf"), 0o666)

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	env.container = "qbt-ai-it-" + hex.EncodeToString(suffix)
	args := []string{
		"run", "-d", "--name", env.container,
		"-e", "QBT_LEGAL_NOTICE=confirm", "-e", "QBT_WEBUI_PORT=8080",
		"-p", "127.0.0.1::8080",
		"-v", filepath.Join(work, "config") + ":/config",
		"-v", env.downloads + ":/downloads",
		env.image,
	}
	if out, err := exec.Command(rt, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s run: %w\n%s", rt, err, out)
	}
	out, err := exec.Command(rt, "port", env.container, "8080/tcp").Output()
	if err != nil {
		return fmt.Errorf("%s port: %w", rt, err)
	}
	addr := strings.TrimSpace(strings.Split(strings.TrimSpace(string(out)), "\n")[0])
	env.url = "http://" + addr

	deadline := time.Now().Add(60 * time.Second)
	for {
		resp, err := http.Get(env.url + "/api/v2/app/version")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			logs, _ := exec.Command(rt, "logs", env.container).CombinedOutput()
			return fmt.Errorf("the WebUI did not come up at %s: %w\n%s", env.url, err, logs)
		}
		time.Sleep(300 * time.Millisecond)
	}

	env.binary = filepath.Join(work, "qbt-ai")
	if os.PathSeparator == '\\' {
		env.binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", env.binary, "./cmd/qbt-ai")
	build.Dir = repoRoot()
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %w\n%s", err, out)
	}

	schemaJSON, err := os.ReadFile(filepath.Join(repoRoot(), "schema", "qbt-ai.schema.json"))
	if err != nil {
		return err
	}
	if env.validator, err = contract.New(schemaJSON); err != nil {
		return err
	}
	env.paths = env.validator.CommandPaths()
	sort.Slice(env.paths, func(i, j int) bool { return len(env.paths[i]) > len(env.paths[j]) })

	// Log in with the password, and create an API key where the server
	// supports one, so that the bulk of the tests runs on the preferred
	// authentication method.
	client := qbt.New(qbt.Options{BaseURL: env.url, Username: username, Password: password})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer client.Close(ctx)
	// The server may accept connections a moment before it accepts logins.
	for i := 0; ; i++ {
		if env.version, err = client.ServerVersion(ctx); err == nil {
			break
		}
		if i > 20 {
			return fmt.Errorf("cannot log in to the test instance: %w", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if env.version.AtLeast(qbt.MustVersion("5.2.0")) {
		var resp struct {
			APIKey string `json:"apiKey"`
		}
		if err := client.PostJSON(ctx, "app/rotateAPIKey", nil, &resp); err != nil {
			return fmt.Errorf("cannot create an API key: %w", err)
		}
		env.apiKey = resp.APIKey
	}
	fmt.Fprintf(os.Stderr, "integration: qBittorrent %s at %s (%s, image %s, api key: %v)\n",
		env.version, env.url, env.runtime, env.image, env.apiKey != "")
	return nil
}

func teardown() {
	if env.container != "" {
		// Files the container created belong to its user; remove them from
		// inside so the host-side cleanup can succeed.
		_ = exec.Command(env.runtime, "exec", env.container, "sh", "-c", "rm -rf /downloads/* /downloads/.[!.]* /config/* 2>/dev/null").Run()
		_ = exec.Command(env.runtime, "rm", "-f", env.container).Run()
	}
	if env.workDir != "" {
		_ = os.RemoveAll(env.workDir)
	}
}

// result is the outcome of one qbt-ai invocation.
type result struct {
	t      *testing.T
	args   []string
	exit   int
	stdout string
	stderr string
}

// qbtEnv is the environment for the binary: isolated config directory and
// the test instance's credentials.
func qbtEnv(t *testing.T, extra ...string) []string {
	e := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"XDG_CONFIG_HOME=" + t.TempDir(),
		"QBT_AI_URL=" + env.url,
	}
	if env.apiKey != "" {
		e = append(e, "QBT_AI_API_KEY="+env.apiKey)
	} else {
		e = append(e, "QBT_AI_USERNAME="+username, "QBT_AI_PASSWORD="+password)
	}
	return append(e, extra...)
}

// q runs the binary with the default credentials.
func q(t *testing.T, args ...string) result {
	t.Helper()
	return qEnv(t, qbtEnv(t), args...)
}

func qEnv(t *testing.T, environ []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(env.binary, args...)
	cmd.Env = environ
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	exit := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		exit = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("cannot run qbt-ai: %v", err)
	}
	r := result{t: t, args: args, exit: exit, stdout: stdout.String(), stderr: stderr.String()}
	for _, secret := range []string{password, env.apiKey} {
		if secret != "" && (strings.Contains(r.stdout, secret) || strings.Contains(r.stderr, secret)) && !allowsSecret(args) {
			t.Errorf("qbt-ai %s: a credential appears in the output", strings.Join(args, " "))
		}
	}
	return r
}

// allowsSecret names the invocations that are allowed to print a credential.
func allowsSecret(args []string) bool {
	joined := strings.Join(args, " ")
	return strings.Contains(joined, "--reveal") || strings.Contains(joined, "--show-secrets")
}

func commandPath(args []string) string {
	// Boolean global flags may precede the command.
	for len(args) > 0 && (args[0] == "--verbose" || args[0] == "--human") {
		args = args[1:]
	}
	joined := strings.Join(args, " ") + " "
	for _, p := range env.paths {
		if strings.HasPrefix(joined, p+" ") {
			return p
		}
	}
	return ""
}

func (r result) doc() map[string]any {
	r.t.Helper()
	if !strings.HasSuffix(r.stdout, "\n") || strings.Count(strings.TrimSpace(r.stdout), "\n") != 0 {
		r.t.Fatalf("qbt-ai %s: stdout is not exactly one line of JSON:\n%q\nstderr: %s", strings.Join(r.args, " "), clip(r.stdout), r.stderr)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &m); err != nil {
		r.t.Fatalf("qbt-ai %s: stdout is not a JSON object: %v\n%s", strings.Join(r.args, " "), err, clip(r.stdout))
	}
	return m
}

// ok asserts success, validates the document against the committed schema,
// and records the command as covered.
func (r result) ok() map[string]any {
	r.t.Helper()
	return r.okAs("")
}

// okAs is ok with an explicit definition name. "partial:Torrent" validates
// the elements of `torrents` as a subset of Torrent (for --fields).
func (r result) okAs(def string) map[string]any {
	r.t.Helper()
	if r.exit != 0 {
		r.t.Fatalf("qbt-ai %s: exit %d, want 0\nstdout: %s\nstderr: %s", strings.Join(r.args, " "), r.exit, clip(r.stdout), r.stderr)
	}
	m := r.doc()
	path := commandPath(r.args)
	if path == "" {
		r.t.Fatalf("qbt-ai %s: cannot tell which command this is", strings.Join(r.args, " "))
	}
	switch {
	case strings.HasPrefix(def, "partial:"):
		items, _ := m["torrents"].([]any)
		for _, item := range items {
			raw, _ := json.Marshal(item)
			if err := env.validator.ValidatePartial(strings.TrimPrefix(def, "partial:"), raw); err != nil {
				r.t.Errorf("qbt-ai %s: %v", strings.Join(r.args, " "), err)
			}
		}
	default:
		if def == "" {
			var err error
			if def, err = env.validator.OutputRef(path); err != nil {
				r.t.Fatal(err)
			}
		}
		if err := env.validator.Validate(def, []byte(r.stdout)); err != nil {
			r.t.Errorf("qbt-ai %s: %v\noutput: %s", strings.Join(r.args, " "), err, clip(r.stdout))
		}
	}
	env.mu.Lock()
	env.covered[path] = true
	env.mu.Unlock()
	return m
}

// fails asserts a failure with the given code and exit status and validates
// the error document.
func (r result) fails(code string, exit int) map[string]any {
	r.t.Helper()
	m := r.doc()
	e, _ := m["error"].(map[string]any)
	if e == nil {
		r.t.Fatalf("qbt-ai %s: want error %s, got success: %s", strings.Join(r.args, " "), code, clip(r.stdout))
	}
	if e["code"] != code || r.exit != exit {
		r.t.Fatalf("qbt-ai %s: got error %v with exit %d, want %s with exit %d\n%s", strings.Join(r.args, " "), e["code"], r.exit, code, exit, clip(r.stdout))
	}
	if err := env.validator.Validate("ErrorDocument", []byte(r.stdout)); err != nil {
		r.t.Errorf("qbt-ai %s: %v", strings.Join(r.args, " "), err)
	}
	if hint, _ := e["hint"].(string); strings.TrimSpace(hint) == "" {
		r.t.Errorf("qbt-ai %s: error without a hint", strings.Join(r.args, " "))
	}
	return e
}

func clip(s string) string {
	if len(s) > 2000 {
		return s[:2000] + "..."
	}
	return s
}

func atLeast(v string) bool { return env.version.AtLeast(qbt.MustVersion(v)) }

// needs skips the test on servers older than v.
func needs(t *testing.T, v string) {
	t.Helper()
	if !atLeast(v) {
		t.Skipf("needs qBittorrent %s, the test server runs %s", v, env.version)
	}
}

// testTorrent is a generated torrent with known content.
type testTorrent struct {
	name  string
	hash  string
	path  string // local .torrent file
	files []torrentfile.File
}

// newTorrent generates a torrent from random bytes. With seeded, the
// content is placed in the server's download directory first, so that the
// torrent is complete as soon as qBittorrent has checked it; this is how the
// tests get a finished download without any peer or tracker.
func newTorrent(t *testing.T, name string, seeded bool) testTorrent {
	t.Helper()
	blob := make([]byte, 96*1024)
	if _, err := rand.Read(blob); err != nil {
		t.Fatal(err)
	}
	files := []torrentfile.File{
		{Path: []string{"first.bin"}, Data: blob[:64*1024]},
		{Path: []string{"sub", "second.bin"}, Data: blob[64*1024:]},
	}
	data, err := torrentfile.Build(name, files, 16*1024, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	info, err := torrentfile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name+".torrent")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if seeded {
		for _, f := range files {
			full := filepath.Join(append([]string{env.downloads, name}, f.Path...)...)
			if err := os.MkdirAll(filepath.Dir(full), 0o777); err != nil {
				t.Fatal(err)
			}
			_ = os.Chmod(filepath.Dir(full), 0o777)
			if err := os.WriteFile(full, f.Data, 0o666); err != nil {
				t.Fatal(err)
			}
			_ = os.Chmod(full, 0o666)
		}
		_ = os.Chmod(filepath.Join(env.downloads, name), 0o777)
	}
	tt := testTorrent{name: name, hash: info.ID, path: path, files: files}
	t.Cleanup(func() {
		// Leave the instance clean for the next test.
		qEnv(t, qbtEnv(t), "torrent", "delete", tt.hash, "--delete-files", "--yes")
	})
	return tt
}

// uniq returns a name that is unique within the test run.
func uniq(prefix string) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func strs(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, len(arr))
	for i, a := range arr {
		out[i], _ = a.(string)
	}
	return out
}

func torrents(doc map[string]any) []map[string]any {
	arr, _ := doc["torrents"].([]any)
	out := make([]map[string]any, len(arr))
	for i, a := range arr {
		out[i], _ = a.(map[string]any)
	}
	return out
}

// notCovered lists commands that the integration suite deliberately does not
// run, with the reason. Everything else must be exercised against the real
// server, or the suite fails.
var notCovered = map[string]string{
	"torrent ssl set":      "needs an SSL torrent and a matching certificate chain; the request format is covered by the unit tests",
	"search plugin update": "makes qBittorrent contact its plugin update server; this suite causes no traffic outside the container",
}

// sessionBound lists the commands that cannot succeed when qBittorrent keeps
// search jobs per login session and the suite uses password login.
var sessionBound = map[string]bool{"search start": true, "search results": true, "search stop": true, "search delete": true}

func reportCoverage() int {
	var missing []string
	for _, p := range env.paths {
		if env.covered[p] {
			continue
		}
		if _, excused := notCovered[p]; excused {
			continue
		}
		if v := env.validator.MinVersion(p); v != "" && !atLeast(v) {
			continue
		}
		if sessionBound[p] && !persistentJobs() {
			continue
		}
		missing = append(missing, p)
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "\nintegration: %d command(s) were never run successfully against the real server:\n  %s\n"+
			"Add a test, or list the command in notCovered with the reason.\n", len(missing), strings.Join(missing, "\n  "))
		return 1
	}
	fmt.Fprintf(os.Stderr, "integration: all %d commands ran against qBittorrent %s (%d excused)\n", len(env.paths), env.version, len(notCovered))
	return 0
}

// eventually polls until check passes. Some torrent properties (libtorrent
// flags such as super seeding) are applied by the server asynchronously.
func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Errorf("timed out waiting for: %s", what)
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// with returns a copy of base extended by extra, so that environments built
// from the same base never share a backing array.
func with(base []string, extra ...string) []string {
	return append(append([]string{}, base...), extra...)
}
