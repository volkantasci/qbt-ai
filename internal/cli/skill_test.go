package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// shellSplit splits a command line the way a POSIX shell would, far enough
// for the examples in the documentation: quotes group, backslash escapes
// inside double quotes are kept literally.
func shellSplit(line string) []string {
	var args []string
	var cur strings.Builder
	quote := rune(0)
	started := false
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, started = r, true
		case r == ' ' || r == '\t':
			if started {
				args = append(args, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started {
		args = append(args, cur.String())
	}
	return args
}

var inlineCommand = regexp.MustCompile("`(qbt-ai [^`]+)`")

// documentedCommands extracts every qbt-ai command line from a Markdown
// file: lines of fenced code blocks and inline code spans.
func documentedCommands(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	inBlock := false
	pending := ""
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inBlock = !inBlock
			continue
		}
		if inBlock {
			if pending != "" {
				trimmed = pending + " " + trimmed
				pending = ""
			}
			if strings.HasSuffix(trimmed, `\`) {
				pending = strings.TrimSuffix(trimmed, `\`)
				continue
			}
			trimmed = strings.TrimPrefix(trimmed, "$ ")
			if strings.HasPrefix(trimmed, "qbt-ai ") {
				// Drop a trailing shell comment.
				if i := strings.Index(trimmed, "  #"); i >= 0 {
					trimmed = trimmed[:i]
				}
				out = append(out, strings.TrimSpace(trimmed))
			}
			continue
		}
		for _, m := range inlineCommand.FindAllStringSubmatch(line, -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// TestDocumentedCommandsExist keeps the skill and the README honest: every
// command line they show must name a real command and only flags that
// command accepts. The skill is what an agent reads instead of the code, so
// a stale example there is a bug.
func TestDocumentedCommandsExist(t *testing.T) {
	files := []string{"../../README.md"}
	for _, pattern := range []string{"../../skill/qbt-ai/*.md", "../../skill/qbt-ai/references/*.md"} {
		matches, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	if len(files) < 5 {
		t.Fatalf("expected the README, SKILL.md and the reference files, found %v", files)
	}
	checked := 0
	for _, file := range files {
		for _, line := range documentedCommands(t, filepath.FromSlash(file)) {
			args := shellSplit(line)[1:]
			if len(args) == 0 {
				continue
			}
			a := &app{stdout: os.Stdout, stderr: os.Stderr}
			a.build()
			cmd, rest, err := a.root.Find(args)
			if err != nil || cmd == a.root && !strings.HasPrefix(args[0], "-") {
				t.Errorf("%s: `%s` does not name a command", filepath.Base(file), line)
				continue
			}
			if isGroup(cmd) && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") && !strings.ContainsAny(rest[0], "<[.") {
				t.Errorf("%s: `%s`: %q is not a subcommand of `%s`", filepath.Base(file), line, rest[0], cmd.CommandPath())
				continue
			}
			if err := cmd.ParseFlags(rest); err != nil {
				t.Errorf("%s: `%s`: %v", filepath.Base(file), line, err)
			}
			checked++
		}
	}
	if checked < 60 {
		t.Errorf("only %d documented command lines were found; the extraction is probably broken", checked)
	}
}

func isGroup(cmd *cobra.Command) bool { return cmd.HasSubCommands() }
