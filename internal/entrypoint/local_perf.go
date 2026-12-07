//go:build perf

package entrypoint

// Profiles for performance work: built only with -tags perf, so the server
// as it runs never has them. It serves net/http/pprof on the loopback
// (BELFAST_PPROF, 127.0.0.1:6060 by default), for go tool pprof:
//
//	go build -tags perf -o bin/belfast-perf.exe ./cmd/belfast
//	go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30

import (
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"

	"github.com/ggmolly/belfast/internal/logger"
)

func init() {
	addr := os.Getenv("BELFAST_PPROF")
	if addr == "" {
		addr = "127.0.0.1:6060"
	}
	if host, _, err := net.SplitHostPort(addr); err != nil || (host != "127.0.0.1" && host != "localhost") {
		logger.WithFields("Perf").Warn("BELFAST_PPROF has to be on the loopback: profiles off")
		return
	}
	go func() {
		logger.WithFields("Perf", logger.FieldValue("addr", addr)).Info("pprof on")
		if err := http.ListenAndServe(addr, nil); err != nil {
			logger.WithFields("Perf").Warn("pprof: " + err.Error())
		}
	}()
}
