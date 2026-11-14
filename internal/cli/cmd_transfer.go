package cli

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:      "transfer info",
			Summary:   "Show global transfer speeds, session totals, and the limits in force",
			Long:      "`connection_status` firewalled means qBittorrent cannot accept incoming connections; downloads work but find fewer peers.",
			Endpoints: []string{"transfer/info", "transfer/speedLimitsMode"},
			Output:    model.TransferInfo{},
			Examples:  []string{"qbt-ai transfer info"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				var info struct {
					ConnectionStatus string `json:"connection_status"`
					DHTNodes         int    `json:"dht_nodes"`
					DLInfoSpeed      int64  `json:"dl_info_speed"`
					DLInfoData       int64  `json:"dl_info_data"`
					DLRateLimit      int64  `json:"dl_rate_limit"`
					UPInfoSpeed      int64  `json:"up_info_speed"`
					UPInfoData       int64  `json:"up_info_data"`
					UPRateLimit      int64  `json:"up_rate_limit"`
					ExternalV4       string `json:"last_external_address_v4"`
					ExternalV6       string `json:"last_external_address_v6"`
				}
				if err := client.GetJSON(c, "transfer/info", nil, &info); err != nil {
					return nil, err
				}
				alt, err := altSpeedEnabled(c, client)
				if err != nil {
					return nil, err
				}
				return model.TransferInfo{
					ConnectionStatus: info.ConnectionStatus, DHTNodes: info.DHTNodes,
					DLSpeed: info.DLInfoSpeed, UPSpeed: info.UPInfoSpeed,
					SessionDownloaded: info.DLInfoData, SessionUploaded: info.UPInfoData,
					DLLimit: positive(info.DLRateLimit), UPLimit: positive(info.UPRateLimit),
					AltSpeedEnabled:   alt,
					ExternalAddressV4: strOrNil(info.ExternalV4), ExternalAddressV6: strOrNil(info.ExternalV6),
				}, nil
			},
		},
		{
			Path:      "transfer limits get",
			Summary:   "Show the global speed limits, regular and alternative",
			Endpoints: []string{"transfer/getSpeedLimits", "transfer/downloadLimit", "transfer/uploadLimit", "app/preferences", "transfer/speedLimitsMode"},
			Output:    model.SpeedLimits{},
			Examples:  []string{"qbt-ai transfer limits get"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				return readSpeedLimits(c, client)
			},
		},
		{
			Path:    "transfer limits set",
			Summary: "Change the global speed limits",
			Long: "Limits are bytes per second or `unlimited`. --dl and --up are the regular limits; --alt-dl and --alt-up " +
				"apply while alternative speed mode is on (`transfer alt-speed set on`). Limits not mentioned are left alone. " +
				"This changes a global setting, so it needs --yes; the confirmation shows each limit's old and new value.",
			Mutating: true,
			Confirm:  ConfirmAlways,
			Endpoints: []string{"transfer/getSpeedLimits", "transfer/setSpeedLimits", "transfer/setDownloadLimit", "transfer/setUploadLimit",
				"transfer/downloadLimit", "transfer/uploadLimit", "app/preferences", "app/setPreferences", "transfer/speedLimitsMode"},
			Output: model.Action{},
			Examples: []string{
				"qbt-ai transfer limits set --dl 10485760 --up 1048576 --yes",
				"qbt-ai transfer limits set --dl unlimited --dry-run",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("dl", "", "Regular download limit in bytes per second, or `unlimited`")
				fs.String("up", "", "Regular upload limit in bytes per second, or `unlimited`")
				fs.String("alt-dl", "", "Alternative download limit in bytes per second, or `unlimited`")
				fs.String("alt-up", "", "Alternative upload limit in bytes per second, or `unlimited`")
			},
			Run: runLimitsSet,
		},
		{
			Path:      "transfer alt-speed get",
			Summary:   "Show whether alternative speed limits are in force",
			Endpoints: []string{"transfer/speedLimitsMode"},
			Output:    model.AltSpeed{},
			Examples:  []string{"qbt-ai transfer alt-speed get"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				on, err := altSpeedEnabled(c, client)
				if err != nil {
					return nil, err
				}
				return model.AltSpeed{AltSpeedEnabled: on}, nil
			},
		},
		{
			Path:    "transfer alt-speed set",
			Summary: "Turn alternative speed limits on or off",
			Long: "With `on`, the alternative limits from `transfer limits get` replace the regular ones. " +
				"Setting the mode it already has is harmless. Needs --yes because it changes a global setting.",
			Args:      []Arg{{Name: "mode", Required: true, Desc: "on or off"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"transfer/speedLimitsMode", "transfer/setSpeedLimitsMode"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai transfer alt-speed set on --yes", "qbt-ai transfer alt-speed set off --yes"},
			Run: func(c *Ctx) (any, error) {
				mode := strings.ToLower(c.Args[0])
				if mode != "on" && mode != "off" {
					return nil, c.invalid("the mode must be `on` or `off`, got %q", c.Args[0])
				}
				want := mode == "on"
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				cur, err := altSpeedEnabled(c, client)
				if err != nil {
					return nil, err
				}
				act := model.NewAction("transfer.alt_speed.set", "alt_speed_enabled").
					WithChanges([]model.Change{{Key: "alt_speed_enabled", From: cur, To: want}}).
					WithMessage("transfer alt-speed set would turn alternative speed limits %s (currently %s)", mode, onOff(cur))
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				val := "0"
				if want {
					val = "1"
				}
				if _, err := client.Post(c, "transfer/setSpeedLimitsMode", url.Values{"mode": {val}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:       "transfer pause",
			Summary:    "Pause the whole session: every torrent stops transferring",
			Long:       "Individual torrents keep their own started/stopped state and continue when the session is resumed with `transfer resume`. `status` reports `session_paused`.",
			Mutating:   true,
			Confirm:    ConfirmAlways,
			MinVersion: "5.3.0",
			Endpoints:  []string{"transfer/pauseSession"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai transfer pause --yes"},
			Run: func(c *Ctx) (any, error) {
				return sessionToggle(c, "transfer.pause", "transfer/pauseSession", "transfer pause would stop all transfers of every torrent until `transfer resume`")
			},
		},
		{
			Path:       "transfer resume",
			Summary:    "Resume a paused session",
			Mutating:   true,
			MinVersion: "5.3.0",
			Endpoints:  []string{"transfer/resumeSession"},
			Output:     model.Action{},
			Examples:   []string{"qbt-ai transfer resume"},
			Run: func(c *Ctx) (any, error) {
				return sessionToggle(c, "transfer.resume", "transfer/resumeSession", "")
			},
		},
		{
			Path:    "transfer ban-peers",
			Summary: "Ban peer IP addresses permanently",
			Long: "The addresses are added to qBittorrent's banned IP list and stay banned until removed from the " +
				"`banned_IPs` preference. Peer addresses come from `torrent peers list` (the `address` field).",
			Args:      []Arg{{Name: "peer", Required: true, Repeatable: true, Desc: "Peer address as ip:port"}},
			Mutating:  true,
			Confirm:   ConfirmAlways,
			Endpoints: []string{"transfer/banPeers"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai transfer ban-peers 203.0.113.7:51413 --yes"},
			Run: func(c *Ctx) (any, error) {
				for _, p := range c.Args {
					if !validPeer(p) {
						return nil, c.invalid("%q is not a peer address", p).
							WithHint("Use ip:port as printed by `qbt-ai torrent peers list <hash>`, for example 203.0.113.7:51413.")
					}
				}
				act := model.NewAction("transfer.ban_peers", c.Args...).
					WithMessage("transfer ban-peers would permanently ban %d address(es)", len(c.Args))
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "transfer/banPeers", url.Values{"peers": {strings.Join(c.Args, "|")}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
	}
})

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func sessionToggle(c *Ctx, action, endpoint, message string) (any, error) {
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := client.Require(c, "5.3.0", "`"+c.Spec.Path+"`"); err != nil {
		return nil, err
	}
	act := model.NewAction(action, "session")
	if message != "" {
		act.WithMessage("%s", message)
	}
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	if _, err := client.Post(c, endpoint, nil); err != nil {
		return nil, err
	}
	return act, nil
}

func altSpeedEnabled(c *Ctx, client *qbt.Client) (bool, error) {
	body, err := client.Get(c, "transfer/speedLimitsMode", nil)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(body)) == "1", nil
}

type rawLimits struct {
	DL    int64 `json:"dl_limit"`
	UP    int64 `json:"up_limit"`
	AltDL int64 `json:"alt_dl_limit"`
	AltUP int64 `json:"alt_up_limit"`
}

// rawSpeedLimits reads the four global limits. 5.3 has one endpoint for all
// of them; older servers keep the alternative ones only in the preferences.
func rawSpeedLimits(c *Ctx, client *qbt.Client) (rawLimits, bool, error) {
	var lim rawLimits
	ver, err := client.ServerVersion(c)
	if err != nil {
		return lim, false, err
	}
	modern := ver.AtLeast(qbt.MustVersion("5.3.0"))
	if modern {
		return lim, modern, client.GetJSON(c, "transfer/getSpeedLimits", nil, &lim)
	}
	for endpoint, dst := range map[string]*int64{"transfer/downloadLimit": &lim.DL, "transfer/uploadLimit": &lim.UP} {
		body, err := client.Get(c, endpoint, nil)
		if err != nil {
			return lim, modern, err
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(body)), 10, 64)
		if err != nil {
			return lim, modern, jsonDecode(endpoint, body, new(int64))
		}
		*dst = n
	}
	var prefs rawLimits
	if err := client.GetJSON(c, "app/preferences", nil, &prefs); err != nil {
		return lim, modern, err
	}
	lim.AltDL, lim.AltUP = prefs.AltDL, prefs.AltUP
	return lim, modern, nil
}

func readSpeedLimits(c *Ctx, client *qbt.Client) (*model.SpeedLimits, error) {
	lim, _, err := rawSpeedLimits(c, client)
	if err != nil {
		return nil, err
	}
	alt, err := altSpeedEnabled(c, client)
	if err != nil {
		return nil, err
	}
	return &model.SpeedLimits{
		DLLimit: positive(lim.DL), UPLimit: positive(lim.UP),
		AltDLLimit: positive(lim.AltDL), AltUPLimit: positive(lim.AltUP),
		AltSpeedEnabled: alt,
	}, nil
}

func runLimitsSet(c *Ctx) (any, error) {
	type change struct {
		flag, key string
		dst       *int64
	}
	var want rawLimits
	all := []change{
		{"dl", "dl_limit", &want.DL}, {"up", "up_limit", &want.UP},
		{"alt-dl", "alt_dl_limit", &want.AltDL}, {"alt-up", "alt_up_limit", &want.AltUP},
	}
	given := map[string]bool{}
	for _, ch := range all {
		if c.Changed(ch.flag) {
			n, err := parseSpeedLimit(ch.flag, c.String(ch.flag))
			if err != nil {
				return nil, err
			}
			*ch.dst = n
			given[ch.key] = true
		}
	}
	if len(given) == 0 {
		return nil, c.invalid("`transfer limits set` needs at least one of --dl, --up, --alt-dl, --alt-up")
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	cur, modern, err := rawSpeedLimits(c, client)
	if err != nil {
		return nil, err
	}
	next := cur
	var changes []model.Change
	for _, ch := range []struct {
		key      string
		cur, new *int64
		dst      *int64
	}{
		{"dl_limit", &cur.DL, &want.DL, &next.DL}, {"up_limit", &cur.UP, &want.UP, &next.UP},
		{"alt_dl_limit", &cur.AltDL, &want.AltDL, &next.AltDL}, {"alt_up_limit", &cur.AltUP, &want.AltUP, &next.AltUP},
	} {
		if given[ch.key] {
			*ch.dst = *ch.new
			changes = append(changes, model.Change{Key: ch.key, From: positive(*ch.cur), To: positive(*ch.new)})
		}
	}
	act := model.NewAction("transfer.limits.set").WithChanges(changes).
		WithMessage("transfer limits set would change %d global speed limit(s)", len(changes))
	if doc, err, stop := c.gate(act, false); stop {
		return doc, err
	}
	if modern {
		form := url.Values{
			"dl_limit": {strconv.FormatInt(next.DL, 10)}, "up_limit": {strconv.FormatInt(next.UP, 10)},
			"alt_dl_limit": {strconv.FormatInt(next.AltDL, 10)}, "alt_up_limit": {strconv.FormatInt(next.AltUP, 10)},
		}
		if _, err := client.Post(c, "transfer/setSpeedLimits", form); err != nil {
			return nil, err
		}
		return act, nil
	}
	if given["dl_limit"] {
		if _, err := client.Post(c, "transfer/setDownloadLimit", url.Values{"limit": {strconv.FormatInt(next.DL, 10)}}); err != nil {
			return nil, err
		}
	}
	if given["up_limit"] {
		if _, err := client.Post(c, "transfer/setUploadLimit", url.Values{"limit": {strconv.FormatInt(next.UP, 10)}}); err != nil {
			return nil, err
		}
	}
	if given["alt_dl_limit"] || given["alt_up_limit"] {
		prefs := map[string]int64{}
		if given["alt_dl_limit"] {
			prefs["alt_dl_limit"] = next.AltDL
		}
		if given["alt_up_limit"] {
			prefs["alt_up_limit"] = next.AltUP
		}
		if err := setPreferences(c, client, prefs); err != nil {
			return nil, err
		}
	}
	return act, nil
}
