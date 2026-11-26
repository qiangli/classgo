package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// provisionGrant mirrors outpost's /_periscope/apps/<name>/users wire
// shape (POST body). Kept private — internal HTTP detail, not a public
// model.
type provisionGrant struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
	Role  string `json:"role,omitempty"` // "user" or "admin"; defaults to "user"
}

// ProvisionUser asynchronously pushes a user grant to outpost's
// /_periscope/apps/<AppName>/users relay. Outpost forwards to cloudbox,
// which records a sharee row so the granted email's cloudbox dashboard
// shows the classgo tile. No-op when:
//
//   - Config.Outpost is not fully wired (AdminURL or ProvisioningToken
//     empty). The classgo deployment isn't paired with an outpost yet —
//     skip silently so non-outpost installs aren't affected.
//   - Email is empty (entity has no email on file).
//
// Failures are logged and swallowed. This must not block user creation:
// outpost may be down, cloudbox may be 5xx, the email may already be
// granted — none of those are fatal to classgo's local user record.
// The cooperating-apps contract treats POST as idempotent, so retries
// are safe (and a future enhancement could batch them).
func (a *App) ProvisionUser(email, name, role string) {
	if !a.Outpost.ProvisioningOn() {
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return
	}
	if role == "" {
		role = "user"
	}
	body, _ := json.Marshal(provisionGrant{
		Email: email,
		Name:  strings.TrimSpace(name),
		Role:  role,
	})
	go a.callOutpostRelay(http.MethodPost, a.provisionTarget(""), bytes.NewReader(body))
}

// ProvisionRemoveUser asynchronously revokes a grant via DELETE on the
// outpost relay. Called when classgo deletes a user record. Same
// no-op-on-unwired and fire-and-forget semantics as ProvisionUser.
func (a *App) ProvisionRemoveUser(email string) {
	if !a.Outpost.ProvisioningOn() {
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return
	}
	go a.callOutpostRelay(http.MethodDelete, a.provisionTarget("/"+url.PathEscape(email)), nil)
}

// provisionTarget returns the relay URL with an optional path suffix
// (e.g. "/<email>" for DELETE). Returns "" when AdminURL isn't set;
// callers must check.
func (a *App) provisionTarget(suffix string) string {
	base := strings.TrimRight(strings.TrimSpace(a.Outpost.AdminURL), "/")
	if base == "" {
		return ""
	}
	return base + "/_periscope/apps/" + url.PathEscape(outpostAppName(a)) + "/users" + suffix
}

// callOutpostRelay performs one HTTP call against outpost's relay
// endpoint, logging the outcome. Tests inject a non-default client via
// SetOutpostClient.
func (a *App) callOutpostRelay(method, target string, body io.Reader) {
	if target == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		log.Printf("outpost provision: build request: %v", err)
		return
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+a.Outpost.ProvisioningToken)
	req.Header.Set("Accept", "application/json")

	resp, err := a.outpostHTTPClient().Do(req)
	if err != nil {
		log.Printf("outpost provision %s %s: %v", method, target, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		// Read a small slice of the body so the operator can see what
		// cloudbox actually complained about — capped to keep logs sane.
		var snippet [256]byte
		n, _ := resp.Body.Read(snippet[:])
		log.Printf("outpost provision %s %s: status %d body=%q",
			method, target, resp.StatusCode, snippet[:n])
		return
	}
}

// outpostAppName returns the configured app name, falling back to the
// lowercased classgo Config.AppName. The app name must match the
// `name` field on outpost's AppConfig for the bearer-token lookup to
// resolve.
func outpostAppName(a *App) string {
	if n := strings.TrimSpace(a.Outpost.AppName); n != "" {
		return n
	}
	if n := strings.TrimSpace(a.AppName); n != "" {
		return strings.ToLower(n)
	}
	return "classgo"
}

// outpostHTTPClient is the http.Client used for relay calls. Tests
// override via SetOutpostClient so a httptest.NewServer can stand in
// for outpost. Default is a short-timeout client — the relay is on
// loopback, so anything taking more than a few seconds is broken.
func (a *App) outpostHTTPClient() *http.Client {
	if a.outpostClient != nil {
		return a.outpostClient
	}
	return &http.Client{Timeout: 5 * time.Second}
}

// SetOutpostClient overrides the HTTP client used for outpost relay
// calls. Test-only seam: tests inject a client whose Transport routes
// to a httptest.NewServer mimicking outpost's relay endpoint.
func (a *App) SetOutpostClient(c *http.Client) { a.outpostClient = c }
