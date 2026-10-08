package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	management "github.com/router-for-me/CLIProxyAPI/v8/internal/api/handlers/management"
)

func TestOAuthCallbackPage(t *testing.T) {
	server := newTestServer(t)

	for _, test := range []struct {
		name, query string
		pending     bool
		want        []string
		unwanted    []string
	}{
		{name: "success", query: "code=test-code", pending: true, want: []string{"Codex", "Authentication successful", "window.close"}},
		{name: "denied", query: "error=access_denied", pending: true, want: []string{"Codex", "Authentication failed", "access_denied"}, unwanted: []string{"window.close"}},
		{name: "escapes provider error", query: "error=" + url.QueryEscape("<script>alert(1)</script>"), pending: true, want: []string{"&lt;script&gt;"}, unwanted: []string{"<script>alert"}},
		{name: "unknown state", query: "code=test-code", want: []string{"Authentication failed", "expired or was already used"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := "codex-page-" + strings.ReplaceAll(test.name, " ", "-")
			if test.pending {
				management.RegisterOAuthSession(state, "codex")
				defer management.CompleteOAuthSession(state)
			}
			w := httptest.NewRecorder()
			server.engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/codex/callback?state="+state+"&"+test.query, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("callback: %d", w.Code)
			}
			if contentType := w.Header().Get("Content-Type"); contentType != "text/html; charset=utf-8" {
				t.Fatalf("content type: %q", contentType)
			}
			body := w.Body.String()
			for _, want := range test.want {
				if !strings.Contains(body, want) {
					t.Errorf("page is missing %q", want)
				}
			}
			for _, unwanted := range test.unwanted {
				if strings.Contains(body, unwanted) {
					t.Errorf("page contains %q", unwanted)
				}
			}
		})
	}
}

func TestOAuthCallbackCustomPage(t *testing.T) {
	server := newTestServer(t)
	dir := t.TempDir()

	custom := filepath.Join(dir, "page.html")
	if err := os.WriteFile(custom, []byte(`{{.ProviderID}}|{{.Provider}}|{{.Success}}|{{.Error}}`), 0600); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.html")
	if err := os.WriteFile(broken, []byte(`{{.Provider`), 0600); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, page, query, want string
	}{
		{name: "success", page: custom, query: "code=test-code", want: "anthropic|Claude|true|"},
		{name: "error", page: custom, query: "error=" + url.QueryEscape("a<b"), want: "anthropic|Claude|false|a&lt;b"},
		{name: "broken template falls back", page: broken, query: "code=test-code", want: "Authentication successful"},
		{name: "missing file falls back", page: filepath.Join(dir, "missing.html"), query: "code=test-code", want: "Authentication successful"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server.cfg.OAuthCallbackPage = test.page
			state := "anthropic-page-" + strings.ReplaceAll(test.name, " ", "-")
			management.RegisterOAuthSession(state, "anthropic")
			defer management.CompleteOAuthSession(state)
			w := httptest.NewRecorder()
			server.engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/anthropic/callback?state="+state+"&"+test.query, nil))
			if body := w.Body.String(); !strings.Contains(body, test.want) {
				t.Fatalf("page %q does not contain %q", body, test.want)
			}
		})
	}
}
