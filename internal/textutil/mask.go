package textutil

import (
	"net/url"
	"strings"
)

// MaskURL hides the userinfo of a URL.
func MaskURL(v string) string {
	u, err := url.Parse(v)
	if err != nil {
		return StripUserinfo(v, "***@")
	}
	if u.User == nil {
		return v
	}
	u.User = nil // url.User("***") would print as %2A%2A%2A
	return strings.Replace(u.String(), "://", "://***@", 1)
}

// MaskProxy is MaskURL that also takes a bare user:pass@host:port.
func MaskProxy(v string) string {
	if u, err := url.Parse(v); err == nil && u.Host != "" {
		return MaskURL(v)
	}
	at := strings.LastIndex(v, "@")
	if at < 0 {
		return v
	}
	start := 0
	if i := strings.Index(v, "://"); i >= 0 && i < at {
		start = i + 3
	}
	return v[:start] + "***" + v[at:]
}

// urlSettings hold URLs that may carry credentials.
var urlSettings = map[string]bool{"network.all_proxy": true, "engine.attach_url": true}

// MaskSetting hides credentials in a setting's value.
func MaskSetting(key string, v any) any {
	if s, ok := v.(string); ok && urlSettings[key] {
		return MaskProxy(s)
	}
	return v
}
