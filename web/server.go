// Package web serves the meitheal browser UI and its JSON API on loopback.
// The server keeps no state: the browser holds the table and posts it for
// every check.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/CathalByrneGit/meitheal/pack"
)

// defaultAddr is used when Config.Addr is empty.
const defaultAddr = "127.0.0.1:8080"

// Config describes one server.
type Config struct {
	Addr     string // host:port to listen on; loopback only. Default 127.0.0.1:8080
	Packages []*pack.Package
	OCRKit   string // path to the ocrkit binary, "" if none
	Version  string
	Browser  bool // running as WebAssembly inside a page (see Call): no processes, no temporary files
}

type server struct {
	cfg  Config
	pkgs map[string]*pack.Package
}

// Handler returns the UI and API handler for cfg.
func Handler(cfg Config) (http.Handler, error) {
	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}
	if len(cfg.Packages) == 0 {
		return nil, errors.New("web: at least one package is required")
	}
	s := &server{cfg: cfg, pkgs: map[string]*pack.Package{}}
	for _, p := range cfg.Packages {
		if _, dup := s.pkgs[p.Name]; dup {
			return nil, fmt.Errorf("web: duplicate package name %q", p.Name)
		}
		s.pkgs[p.Name] = p
	}
	_, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("web: bad address %q: %w", cfg.Addr, err)
	}
	hosts := []string{"127.0.0.1:" + port, "localhost:" + port}
	if h, _, _ := net.SplitHostPort(cfg.Addr); strings.Contains(h, ":") { // an IPv6 loopback such as ::1
		hosts = append(hosts, "["+h+"]:"+port)
	}
	mux := http.NewServeMux()
	sub, err := fs.Sub(static, "static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/info", s.info)
	s.routes(mux)
	return guard(mux, hosts), nil
}

// guard rejects requests whose Host is not one of allowedHosts (DNS rebinding)
// and state-changing requests from another origin (cross-site posts).
func guard(next http.Handler, allowedHosts []string) http.Handler {
	ok := map[string]bool{}
	for _, h := range allowedHosts {
		ok[strings.ToLower(h)] = true
	}
	clean := func(h string) string {
		host, port, err := net.SplitHostPort(h)
		if err != nil {
			return strings.ToLower(h)
		}
		return strings.ToLower(strings.TrimSuffix(host, ".")) + ":" + port
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ok[clean(r.Host)] {
			fail(w, http.StatusForbidden, "host not allowed")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" {
				if !ok[clean(strings.TrimPrefix(o, "http://"))] || !strings.HasPrefix(o, "http://") {
					fail(w, http.StatusForbidden, "cross-origin request refused")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *server) info(w http.ResponseWriter, r *http.Request) {
	type pkg struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Version     string `json:"version"`
		Description string `json:"description"`
	}
	out := struct {
		Version  string `json:"version"`
		OCRKit   string `json:"ocrkit"`
		Browser  bool   `json:"browser,omitempty"`
		Packages []pkg  `json:"packages"`
	}{Version: s.cfg.Version, OCRKit: s.cfg.OCRKit, Browser: s.cfg.Browser}
	for _, p := range s.cfg.Packages {
		out.Packages = append(out.Packages, pkg{p.Name, p.Name, p.Version, p.Description})
	}
	writeJSON(w, 200, out)
}

// routes registers the endpoints added by later files.
func (s *server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/packages/{id}", s.packageDetail)
	mux.HandleFunc("POST /api/check", s.check)
	mux.HandleFunc("POST /api/export", s.export)
	mux.HandleFunc("POST /api/read", s.read)
}

func loopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("bad address %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("address %q is not loopback: meitheal serve only listens on 127.0.0.1, ::1 or localhost", addr)
}

// Serve runs the server until ctx is cancelled or SIGINT/SIGTERM arrives.
func Serve(ctx context.Context, cfg Config) error {
	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}
	if err := loopback(cfg.Addr); err != nil {
		return err
	}
	h, err := Handler(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	fmt.Printf("meitheal listening on http://%s\n", ln.Addr())
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sh)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
