package cli

import (
	"math"
	"strconv"
	"strings"

	"github.com/volkantasci/qbt-ai/internal/output"
)

// parseSpeedLimit reads a speed limit flag: a number of bytes per second, or
// "unlimited" (0 also means unlimited, as in qBittorrent).
func parseSpeedLimit(flag, s string) (int64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "unlimited" || s == "none" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, output.Errorf(output.CodeInvalidArgument, "--%s must be a whole number of bytes per second or `unlimited`, got %q", flag, s).
			WithHint("Speeds are plain bytes per second with no unit suffix: 1048576 is 1 MiB/s, 524288 is 512 KiB/s. Use `unlimited` to remove the limit.")
	}
	return n, nil
}

// Share limit sentinels of the qBittorrent API.
const (
	apiLimitGlobal    = -2
	apiLimitUnlimited = -1
)

// parseRatioLimit reads --ratio-limit: a ratio, "global", or "unlimited".
func parseRatioLimit(flag, s string) (float64, error) {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "global", "default":
		return apiLimitGlobal, nil
	case "unlimited", "none":
		return apiLimitUnlimited, nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, output.Errorf(output.CodeInvalidArgument, "--%s must be a ratio such as 2.0, `global`, or `unlimited`, got %q", flag, s).
			WithHint("Use a non-negative number (1.5 means upload 1.5 times the download), `global` to follow the global setting, or `unlimited`.")
	}
	return f, nil
}

// parseTimeLimit reads a seeding time limit in seconds, "global", or
// "unlimited", and returns the API value in minutes (rounded up, because the
// server stores whole minutes).
func parseTimeLimit(flag, s string) (int64, error) {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "global", "default":
		return apiLimitGlobal, nil
	case "unlimited", "none":
		return apiLimitUnlimited, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return 0, output.Errorf(output.CodeInvalidArgument, "--%s must be a number of seconds, `global`, or `unlimited`, got %q", flag, s).
			WithHint("Durations are whole seconds with no unit suffix: 86400 is one day. qBittorrent stores minutes, so the value is rounded up to a multiple of 60.")
	}
	return (n + 59) / 60, nil
}

var shareLimitActions = []string{"default", "stop", "remove", "remove_with_content", "enable_super_seeding"}

// shareLimitActionAPI converts an output action name to the API's.
func shareLimitActionAPI(s string) string {
	switch s {
	case "stop":
		return "Stop"
	case "remove":
		return "Remove"
	case "remove_with_content":
		return "RemoveWithContent"
	case "enable_super_seeding":
		return "EnableSuperSeeding"
	default:
		return "Default"
	}
}

func formatFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
