package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/contract"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

var update = flag.Bool("update", false, "rewrite schema/qbt-ai.schema.json from the code")

const schemaPath = "../../schema/qbt-ai.schema.json"

// result is the outcome of one qbt-ai invocation.
type result struct {
	t      *testing.T
	args   []string
	exit   int
	stdout string
	stderr string
}

// run invokes qbt-ai in-process against the fake server with a clean
// environment: an empty config directory and API-key credentials.
func run(t *testing.T, srv *qbttest.Server, args ...string) result {
	t.Helper()
	isolate(t)
	if srv != nil {
		t.Setenv("QBT_AI_URL", srv.URL)
		if srv.APIKey != "" {
			t.Setenv("QBT_AI_API_KEY", srv.APIKey)
		}
	}
	return runRaw(t, args...)
}

// isolate points the config lookup at an empty directory and clears every
// QBT_AI_* variable, so tests never read the developer's real configuration.
func isolate(t *testing.T) {
	t.Helper()
	if os.Getenv("QBT_AI_TEST_ISOLATED") == t.Name() {
		return
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "QBT_AI_") {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir) // where the config lives on Windows
	t.Setenv("QBT_AI_TEST_ISOLATED", t.Name())
}

func runRaw(t *testing.T, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exit := RunContext(context.Background(), args, &stdout, &stderr)
	return result{t: t, args: args, exit: exit, stdout: stdout.String(), stderr: stderr.String()}
}

// doc parses stdout, failing unless it is exactly one JSON object and a
// trailing newline.
func (r result) doc() map[string]any {
	r.t.Helper()
	if !strings.HasSuffix(r.stdout, "\n") || strings.Count(strings.TrimSpace(r.stdout), "\n") != 0 {
		r.t.Fatalf("qbt-ai %s: stdout is not exactly one line of JSON:\n%q", strings.Join(r.args, " "), r.stdout)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &m); err != nil {
		r.t.Fatalf("qbt-ai %s: stdout is not a JSON object: %v\n%s", strings.Join(r.args, " "), err, r.stdout)
	}
	return m
}

// ok asserts success and returns the document.
func (r result) ok() map[string]any {
	r.t.Helper()
	if r.exit != 0 {
		r.t.Fatalf("qbt-ai %s: exit %d, want 0\nstdout: %s\nstderr: %s", strings.Join(r.args, " "), r.exit, r.stdout, r.stderr)
	}
	m := r.doc()
	if _, bad := m["error"]; bad {
		r.t.Fatalf("qbt-ai %s: exit 0 but the document has an error key: %s", strings.Join(r.args, " "), r.stdout)
	}
	return m
}

// fails asserts a failure with the given code, validates the error document
// against the contract, and returns the error object.
func (r result) fails(code output.Code) map[string]any {
	r.t.Helper()
	m := r.doc()
	e, _ := m["error"].(map[string]any)
	if e == nil {
		r.t.Fatalf("qbt-ai %s: want error %s, got success: %s", strings.Join(r.args, " "), code, r.stdout)
	}
	if e["code"] != string(code) {
		r.t.Fatalf("qbt-ai %s: error code %v, want %s\n%s", strings.Join(r.args, " "), e["code"], code, r.stdout)
	}
	if want := output.ExitCode(code); r.exit != want {
		r.t.Fatalf("qbt-ai %s: exit %d, want %d for %s", strings.Join(r.args, " "), r.exit, want, code)
	}
	if hint, _ := e["hint"].(string); strings.TrimSpace(hint) == "" {
		r.t.Errorf("qbt-ai %s: error %s has no hint: %s", strings.Join(r.args, " "), code, r.stdout)
	}
	if err := validator(r.t).Validate("ErrorDocument", []byte(r.stdout)); err != nil {
		r.t.Errorf("qbt-ai %s: %v", strings.Join(r.args, " "), err)
	}
	return e
}

var (
	validatorOnce sync.Once
	validatorVal  *contract.Validator
	validatorErr  error
)

// validator loads the committed schema, which is the contract of record.
func validator(t *testing.T) *contract.Validator {
	t.Helper()
	validatorOnce.Do(func() {
		data, err := os.ReadFile(filepath.FromSlash(schemaPath))
		if err != nil {
			validatorErr = err
			return
		}
		validatorVal, validatorErr = contract.New(data)
	})
	if validatorErr != nil {
		t.Fatalf("cannot load %s: %v (run `go test ./internal/cli -run TestSchemaGolden -update`)", schemaPath, validatorErr)
	}
	return validatorVal
}

// details returns error.details.
func details(e map[string]any) map[string]any {
	d, _ := e["details"].(map[string]any)
	return d
}

func strs(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, len(arr))
	for i, a := range arr {
		out[i], _ = a.(string)
	}
	return out
}
