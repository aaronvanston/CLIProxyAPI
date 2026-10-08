package api

import (
	"bytes"
	"html/template"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const oauthCallbackExpiredMessage = "This sign-in link has expired or was already used. Start the sign-in again."

// oauthCallbackPage is the data an OAuth callback page template receives.
// Custom templates set with oauth.callback-page get the same fields.
type oauthCallbackPage struct {
	// ProviderID is the callback's provider key, such as "codex".
	ProviderID string
	// Provider is the provider's display name, such as "Codex".
	Provider string
	// Success is false when the provider returned an error or the login session was unknown or expired.
	Success bool
	// Error explains a failed callback. It may come from the provider's redirect, so templates
	// must not mark it safe.
	Error string
}

var oauthCallbackProviderNames = map[string]string{
	"anthropic":   "Claude",
	"codex":       "Codex",
	"antigravity": "Antigravity",
	"devin":       "Devin",
}

var defaultOAuthCallbackTemplate = template.Must(template.New("oauth-callback").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{if .Success}}Authentication successful{{else}}Authentication failed{{end}}</title>
<style>
:root{color-scheme:light dark;--bg:#fafafa;--fg:#18181b;--muted:#71717a;--card:#fff;--border:#e4e4e7;--ok:#16a34a;--bad:#dc2626}
@media (prefers-color-scheme:dark){:root{--bg:#0a0a0a;--fg:#f4f4f5;--muted:#a1a1aa;--card:#141414;--border:#27272a;--ok:#4ade80;--bad:#f87171}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px;background:var(--bg);color:var(--fg);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",system-ui,sans-serif}
main{width:100%;max-width:360px;text-align:center;background:var(--card);border:1px solid var(--border);border-radius:14px;padding:32px 28px 24px}
.icon{width:44px;height:44px;border-radius:50%;margin:0 auto 16px;display:flex;align-items:center;justify-content:center;color:var(--ok);background:color-mix(in srgb,var(--ok) 14%,transparent)}
.failed .icon{color:var(--bad);background:color-mix(in srgb,var(--bad) 14%,transparent)}
.provider{display:inline-block;font-size:12px;font-weight:500;padding:2px 10px;border:1px solid var(--border);border-radius:999px;margin-bottom:12px}
h1{font-size:17px;font-weight:600;margin:0 0 6px}
p{margin:0;color:var(--muted);font-size:13px;overflow-wrap:anywhere}
footer{margin-top:20px;padding-top:14px;border-top:1px solid var(--border);color:var(--muted);font-size:12px}
</style></head>
<body><main class="{{if .Success}}succeeded{{else}}failed{{end}}">
<div class="icon">{{if .Success}}<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>{{else}}<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg>{{end}}</div>
{{if .Provider}}<div class="provider">{{.Provider}}</div>{{end}}
{{if .Success}}<h1>Authentication successful</h1>
<p>You can close this window.</p>
<footer>This window will close automatically in 5 seconds.</footer>
<script>setTimeout(function(){window.close();},5000);</script>
{{else}}<h1>Authentication failed</h1>
<p>{{.Error}}</p>
<footer>Close this window and try again.</footer>
{{end}}</main></body></html>
`))

// writeOAuthCallbackPage renders the result page for a provider's OAuth redirect.
func (s *Server) writeOAuthCallbackPage(c *gin.Context, status int, providerID, errorMessage string) {
	page := oauthCallbackPage{
		ProviderID: providerID,
		Provider:   oauthCallbackProviderNames[providerID],
		Success:    errorMessage == "",
		Error:      errorMessage,
	}
	var body bytes.Buffer
	if tmpl := s.customOAuthCallbackTemplate(); tmpl != nil {
		if errExecute := tmpl.Execute(&body, page); errExecute != nil {
			log.Warnf("oauth callback page: render custom template: %v", errExecute)
			body.Reset()
		}
	}
	if body.Len() == 0 {
		if errExecute := defaultOAuthCallbackTemplate.Execute(&body, page); errExecute != nil {
			log.Errorf("oauth callback page: render default template: %v", errExecute)
			c.String(http.StatusInternalServerError, "failed to render callback page")
			return
		}
	}
	c.Data(status, "text/html; charset=utf-8", body.Bytes())
}

// customOAuthCallbackTemplate reads the configured page on every callback, so an edited
// file applies without a restart. Callbacks are rare enough that caching isn't worth it.
func (s *Server) customOAuthCallbackTemplate() *template.Template {
	cfg := s.getConfig()
	if cfg == nil {
		return nil
	}
	path := strings.TrimSpace(cfg.OAuthCallbackPage)
	if path == "" {
		return nil
	}
	data, errRead := os.ReadFile(path)
	if errRead != nil {
		log.Warnf("oauth callback page: read %s: %v", path, errRead)
		return nil
	}
	tmpl, errParse := template.New("oauth-callback").Parse(string(data))
	if errParse != nil {
		log.Warnf("oauth callback page: parse %s: %v", path, errParse)
		return nil
	}
	return tmpl
}
