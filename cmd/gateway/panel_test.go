package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanel(t *testing.T) {
	p := &panel{dir: t.TempDir(), upstream: "1.1.1.1:53"}
	p.current.Store(&snapshot{Revision: "start", Rules: []string{"example.org"}})
	if err := p.loadToken(); err != nil {
		t.Fatal(err)
	}
	token := p.token
	if err := p.loadToken(); err != nil || token != p.token {
		t.Fatal("token was not persisted")
	}
	handler := p.handler()
	request := func(method, path, body, auth string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
		return w.Body.String()
	}
	for _, path := range []string{"/api/rules", "/api/status", "/api/match?host=test.example"} {
		request("GET", path, "", "", 401)
	}
	if strings.Contains(request("GET", "/", "", "", 200), token) {
		t.Error("token exposed")
	}
	update := `{"revision":"start","rules":["*.Example.org.","test.org"]}`
	request("PUT", "/api/rules", update, "wrong", 401)
	for _, rules := range []string{`[]`, `["bad domain"]`, `["a.org","A.org."]`, `["*."]`} {
		request("PUT", "/api/rules", `{"revision":"start","rules":`+rules+`}`, token, 400)
	}
	var saved snapshot
	if err := json.Unmarshal([]byte(request("PUT", "/api/rules", update, token, 200)), &saved); err != nil {
		t.Fatal(err)
	}
	request("PUT", "/api/rules", update, token, 409)
	if !strings.Contains(request("GET", "/api/match?host=a.example.org", "", token, 200), "*.example.org") {
		t.Fatal("rule not active")
	}
	rules, err := readRules(p.dir, nil)
	if err != nil || strings.Join(rules, " ") != "*.example.org test.org" {
		t.Fatal("saved rules did not survive reload")
	}
	for _, name := range []string{"token", "domains"} {
		info, err := os.Stat(filepath.Join(p.dir, name))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Errorf("incorrect permissions: %s", name)
		}
	}
	p.dir = filepath.Join(p.dir, "missing")
	request(http.MethodPut, "/api/rules", `{"revision":"`+saved.Revision+`","rules":["other.org"]}`, token, 500)
	if p.current.Load().Revision != saved.Revision {
		t.Error("failed write changed active rules")
	}
}
