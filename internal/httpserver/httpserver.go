// Package httpserver provides the HTTP server with Basic Auth and health endpoints.
package httpserver

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/kexi/coding-plan-exporter/internal/domain"
	"github.com/kexi/coding-plan-exporter/internal/metrics"
)

type Config struct {
	ListenAddress string
	Username     string
	Password     string
}

type ReadinessChecker interface {
	IsReady() bool
}

type Server struct {
	httpServer  *http.Server
	listener    net.Listener
	listenerMu  sync.RWMutex
	cfg         Config
	ready       ReadinessChecker
	updateStop  chan struct{}
}

func New(cfg Config, ready ReadinessChecker) *Server {
	mux := http.NewServeMux()

	server := &Server{
		httpServer: &http.Server{
			Addr:    cfg.ListenAddress,
			Handler: mux,
		},
		cfg:        cfg,
		ready:      ready,
		updateStop: make(chan struct{}),
	}

	mux.HandleFunc("/metrics", withBasicAuth(cfg.Username, cfg.Password, promhttp.HandlerFor(prometheus.DefaultGatherer, promhttp.HandlerOpts{})))
	mux.HandleFunc("/healthz", healthzHandler)
	mux.HandleFunc("/readyz", withReadiness(ready, readyzHandler))

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if ready != nil {
					type snapshotter interface {
						GetSnapshot() map[string][]domain.NormalizedQuotaRecord
						GetLastSuccessTimes() map[string]float64
					}
					if s, ok := ready.(snapshotter); ok {
						metrics.Update(s.GetSnapshot(), s.GetLastSuccessTimes())
					}
				}
			case <-server.updateStop:
				return
			}
		}
	}()

	return server
}

func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return err
	}
	s.listenerMu.Lock()
	s.listener = ln
	s.listenerMu.Unlock()
	return s.httpServer.Serve(ln)
}

func (s *Server) Stop(ctx context.Context) error {
	close(s.updateStop)
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) Addr() string {
	s.listenerMu.RLock()
	defer s.listenerMu.RUnlock()
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.httpServer.Addr
}

func healthzHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func readyzHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("READY"))
}

func Ready() bool {
	return true
}

func withReadiness(ready ReadinessChecker, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ready.IsReady() {
			http.Error(w, "NOT READY", http.StatusServiceUnavailable)
			return
		}
		next(w, r)
	}
}

func withBasicAuth(username, password string, next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="metrics"`)
			http.Error(w, "authorization required", http.StatusUnauthorized)
			return
		}

		userMatch := subtle.ConstantTimeCompare([]byte(user), []byte(username)) == 1
		passMatch := subtle.ConstantTimeCompare([]byte(pass), []byte(password)) == 1

		if !userMatch || !passMatch {
			w.Header().Set("WWW-Authenticate", `Basic realm="metrics"`)
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	}
}
