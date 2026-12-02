package app

import (
	"net/url"
	"strings"
)

// normalizeExternalURL gives a bare host the https scheme.
//
// Markdown authors routinely write [百度](www.baidu.com) — the target has no
// scheme, so the browser would treat it as a relative path and the OS handler
// would not know what to do with it. Anything that already carries a scheme
// (https:, mailto:, tel:, …) is passed through untouched.
func normalizeExternalURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return u
	}
	if parsed, err := url.Parse(u); err == nil && parsed.Scheme != "" {
		return u
	}
	return "https://" + u
}
