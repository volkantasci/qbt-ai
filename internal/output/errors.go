// Package output defines the stdout contract of qbt-ai: one JSON document per
// invocation, a fixed set of error codes, and the exit code for each of them.
package output

import (
	"errors"
	"fmt"
)

// Code is a stable, machine-readable error class. The set is closed: agents
// branch on these values, so a code is never renamed or reused.
type Code string

const (
	CodeInternal             Code = "internal"
	CodeInvalidArgument      Code = "invalid_argument"
	CodeConfigError          Code = "config_error"
	CodeUnreachable          Code = "unreachable"
	CodeAuthFailed           Code = "auth_failed"
	CodeForbidden            Code = "forbidden"
	CodeNotFound             Code = "not_found"
	CodeAmbiguousSelector    Code = "ambiguous_selector"
	CodeConflict             Code = "conflict"
	CodeConfirmationRequired Code = "confirmation_required"
	CodeTimeout              Code = "timeout"
	CodeWaitFailed           Code = "wait_failed"
	CodeUnsupported          Code = "unsupported"
	CodeAPIError             Code = "api_error"
)

// CodeInfo documents one error code for `qbt-ai schema`.
type CodeInfo struct {
	Code        Code   `json:"code"`
	ExitCode    int    `json:"exit_code"`
	Description string `json:"description"`
	Action      string `json:"action" desc:"What an agent should do when it sees this code."`
}

// Codes lists every error code in exit-code order. The exit code of a code is
// fixed by its position here and never changes.
var Codes = []CodeInfo{
	{CodeInternal, 1, "A bug in qbt-ai.", "Do not retry. Report the message to the user."},
	{CodeInvalidArgument, 2, "Unknown flag, bad value, missing argument, or no selector.", "Fix the command line using the hint or `qbt-ai schema <command>`."},
	{CodeConfigError, 3, "No URL, no credentials, unreadable config file, or unknown profile.", "Set the flag, environment variable, or config entry named in the hint. Ask the user for credentials; never guess them."},
	{CodeUnreachable, 4, "DNS failure, connection refused, TLS failure, or request timeout.", "Check the URL and that qBittorrent is running. Retrying once is reasonable."},
	{CodeAuthFailed, 5, "The server rejected the API key or the password.", "Do not retry in a loop: qBittorrent bans the client address after repeated failures. Ask the user for correct credentials."},
	{CodeForbidden, 6, "The client address is banned, or the server refused the path.", "Wait out the ban or choose a path the server allows."},
	{CodeNotFound, 7, "A hash, category, tag, rule, feed, search job, or path does not exist.", "Run the list command named in the hint and pick an existing value."},
	{CodeAmbiguousSelector, 8, "A hash prefix matches more than one torrent.", "Pick one of details.candidates and use a longer prefix."},
	{CodeConflict, 9, "The name is taken, the torrent is already present, or the object is in the wrong state.", "Inspect the existing object with the command named in the hint."},
	{CodeConfirmationRequired, 10, "A destructive, bulk, or settings-changing command ran without --yes.", "Show details to the user, then re-run with --yes. Use --dry-run to preview without an error."},
	{CodeTimeout, 11, "A command that waits (`wait`, `search run`, `search plugin install`, `torrent metadata fetch`) ran out of time.", "details holds the last observed state. Raise --timeout or diagnose why there is no progress."},
	{CodeWaitFailed, 12, "A waited-on torrent entered an error state or was removed.", "Run the diagnostic command named in the hint."},
	{CodeUnsupported, 13, "The qBittorrent server is too old for this command.", "Use an alternative command or tell the user which version is required."},
	{CodeAPIError, 14, "qBittorrent answered with something unexpected.", "Retry once. If it persists, report the endpoint and HTTP status to the user."},
}

// ExitCode returns the process exit code for an error code.
func ExitCode(c Code) int {
	for _, info := range Codes {
		if info.Code == c {
			return info.ExitCode
		}
	}
	return 1
}

// Error is the payload of the `error` key in a failure document.
type Error struct {
	Code    Code           `json:"code"`
	Message string         `json:"message"`
	Hint    string         `json:"hint"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// Errorf builds an Error. The hint is added with WithHint.
func Errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// WithHint sets the hint: the next sensible step for the caller.
func (e *Error) WithHint(format string, args ...any) *Error {
	e.Hint = fmt.Sprintf(format, args...)
	return e
}

// WithDetail attaches one structured detail.
func (e *Error) WithDetail(key string, value any) *Error {
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details[key] = value
	return e
}

// AsError converts any error into an *Error; a nil error stays nil. Errors
// that are not already an *Error become `internal`, because every expected
// failure is supposed to be classified where it happens.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		if e.Hint == "" {
			e.Hint = defaultHint(e.Code)
		}
		return e
	}
	return &Error{
		Code:    CodeInternal,
		Message: err.Error(),
		Hint:    defaultHint(CodeInternal),
	}
}

func defaultHint(c Code) string {
	for _, info := range Codes {
		if info.Code == c {
			return info.Action
		}
	}
	return ""
}
