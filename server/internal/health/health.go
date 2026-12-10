// Package health provides liveness and readiness HTTP probes for process lifecycle checks.
package health

import (
	"net/http"
	"sync/atomic"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

const (
	livenessPath  = "/healthz"
	readinessPath = "/readyz"
)

// Probe exposes the process lifecycle state without probing business dependencies.
type Probe struct {
	ready atomic.Bool
}

// NewProbe creates a process probe in the not-ready state.
func NewProbe() *Probe {
	return &Probe{}
}

// SetReady changes whether the process is ready to receive traffic.
func (p *Probe) SetReady(ready bool) {
	if p == nil {
		return
	}
	p.ready.Store(ready)
}

// Register installs liveness and readiness endpoints on the HTTP server.
func Register(server *kratoshttp.Server, probe *Probe) {
	if probe == nil {
		probe = NewProbe()
	}
	server.Handle(livenessPath, http.HandlerFunc(liveness))
	server.Handle(readinessPath, http.HandlerFunc(probe.readiness))
}

func liveness(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	response.WriteHeader(http.StatusOK)
	if request.Method == http.MethodGet {
		_, _ = response.Write([]byte("ok\n"))
	}
}

func (p *Probe) readiness(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if !p.ready.Load() {
		response.WriteHeader(http.StatusServiceUnavailable)
		if request.Method == http.MethodGet {
			_, _ = response.Write([]byte("not ready\n"))
		}
		return
	}

	response.WriteHeader(http.StatusOK)
	if request.Method == http.MethodGet {
		_, _ = response.Write([]byte("ready\n"))
	}
}
