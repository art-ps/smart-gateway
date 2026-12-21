package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/art-ps/smart-gateway/internal/routing"
	"github.com/miekg/dns"
)

//go:embed web/*
var web embed.FS

type snapshot struct {
	Rules    []string `json:"rules"`
	Revision string   `json:"revision"`
}

type panel struct {
	dir, token, upstream, doh, dot string
	ip                             netip.Addr
	current                        atomic.Pointer[snapshot]
	mu                             sync.Mutex
}

func readRules(dir string, defaults []string) ([]string, error) {
	if dir == "" {
		return defaults, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, "domains"))
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(data)), nil
}

func saveFile(dir, name, content string) error {
	f, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(content + "\n")
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func (p *panel) loadToken() error {
	data, err := os.ReadFile(filepath.Join(p.dir, "token"))
	if errors.Is(err, os.ErrNotExist) {
		p.token = rand.Text()
		return saveFile(p.dir, "token", p.token)
	}
	if err != nil {
		return err
	}
	p.token = strings.TrimSpace(string(data))
	if len(p.token) < 24 {
		return errors.New("invalid panel token file")
	}
	return nil
}

func (p *panel) handler() http.Handler {
	mux := http.NewServeMux()
	api := http.NewServeMux()
	static, _ := fs.Sub(web, "web")
	for _, path := range []string{"/{$}", "/style.css", "/app.js"} {
		mux.Handle("GET "+path, http.FileServerFS(static))
	}
	api.HandleFunc("GET /api/rules", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(p.current.Load()) })
	api.HandleFunc("PUT /api/rules", p.update)
	api.HandleFunc("GET /api/status", p.status)
	api.HandleFunc("GET /api/match", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(r.URL.Query().Get("host"), ".")
		if !validHostname(name) {
			w.WriteHeader(400)
			return
		}
		match := ""
		for _, rule := range p.current.Load().Rules {
			if routing.Match(name, []string{rule}) {
				match = rule
				break
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"rule": match, "doh": strings.EqualFold(name, p.doh)})
	})
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.token)) != 1 {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		api.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		mux.ServeHTTP(w, r)
	})
}

func (p *panel) update(w http.ResponseWriter, r *http.Request) {
	var next snapshot
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&next) != nil || dec.Decode(new(any)) != io.EOF || len(next.Rules) > 2048 {
		w.WriteHeader(400)
		return
	}
	seen := make(map[string]bool)
	for i, rule := range next.Rules {
		rule = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(rule)), ".")
		if seen[rule] || strings.HasSuffix(rule, ".") {
			w.WriteHeader(400)
			return
		}
		seen[rule] = true
		next.Rules[i] = rule
	}
	if validateConfig(next.Rules, p.upstream, p.dot) != nil {
		w.WriteHeader(400)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current.Load().Revision != next.Revision {
		w.WriteHeader(409)
		return
	}
	if err := saveFile(p.dir, "domains", strings.Join(next.Rules, "\n")); err != nil {
		w.WriteHeader(500)
		return
	}
	next.Revision = rand.Text()
	p.current.Store(&next)
	json.NewEncoder(w).Encode(next)
}

func (p *panel) status(w http.ResponseWriter, r *http.Request) {
	rule := p.current.Load().Rules[0]
	local := health(p.ip, rule, "127.0.0.1:5353", "127.0.0.1:8443")
	adguard := probeDNS(&dns.Client{Net: "tcp", Timeout: 2 * time.Second}, "adguard:53", p.ip, rule)
	json.NewEncoder(w).Encode(map[string]any{"ip": p.ip.String(), "upstream": p.upstream, "doh": p.doh, "dot": p.dot, "gateway": local == nil, "adguard": adguard == nil})
}
