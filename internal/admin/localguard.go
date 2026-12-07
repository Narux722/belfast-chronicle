package admin

// Local guard of the back-office (local). The panel listens on 127.0.0.1
// only, but without a password any web page open in the PC's browser could
// send it requests: a cross-site POST without a body goes through (no CORS
// preflight), and a DNS rebinding page could even read it. localGuard turns
// down, before any handler:
//   - a request whose Host isn't this machine's loopback (DNS rebinding);
//   - a write (anything but GET/HEAD/OPTIONS) a browser marks as coming from
//     another site (Sec-Fetch-Site cross-site / same-site) or whose Origin
//     isn't the panel's own.
// The panel's own pages, curl and scripts on the PC keep working.

import (
	"net"
	"net/http"
	"net/url"

	"github.com/ggmolly/belfast/internal/logger"
)

func localGuard(addr string, next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(addr)
	localHost := func(host string) bool {
		h, p, err := net.SplitHostPort(host)
		if err != nil {
			h, p = host, ""
		}
		if p != "" && port != "" && p != port {
			return false
		}
		if h == "localhost" {
			return true
		}
		ip := net.ParseIP(h)
		return ip != nil && ip.IsLoopback()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refuse := func(why string) {
			logger.LogEvent("Admin", "Guard", why+": "+r.Method+" "+r.URL.Path+" (host "+r.Host+", origin "+r.Header.Get("Origin")+")", logger.LOG_LEVEL_WARN)
			http.Error(w, "forbidden", http.StatusForbidden)
		}
		if !localHost(r.Host) {
			refuse("host isn't this machine")
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
				refuse("write from another site")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !localHost(u.Host) {
					refuse("write from another origin")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
