package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"classgo/internal/auth"
	"classgo/internal/handlers"
	"classgo/internal/models"
)

// setupOutpostTest builds a test App with a Sessions store and seeds
// one student row that the SSO middleware can resolve by email. The
// returned cleanup closes both the underlying DB and any caller-side
// resources.
func setupOutpostTest(t *testing.T) (*handlers.App, func()) {
	t.Helper()
	app, cleanup := setupTest(t)
	app.Sessions = auth.NewSessionStore()
	// The student S001 (created by setupTest) has no email. Seed one with
	// an email so the SSO lookup-by-email path has something to find.
	app.DB.Exec("INSERT OR REPLACE INTO students (id, first_name, last_name, email, active) VALUES ('S100', 'Carol', 'Diaz', 'carol@example.com', 1)")
	app.DB.Exec("INSERT OR REPLACE INTO teachers (id, first_name, last_name, email) VALUES ('T100', 'Tina', 'Teacher', 'tina@example.com')")
	return app, cleanup
}

// withSSO sets the app's Outpost.SSO toggle and returns a handler chain
// matching production: OutpostSSO wrapping the protected route. The
// real chain in main.go also includes AllowPrivateNetwork, but it
// doesn't gate the SSO middleware behavior so we omit it in tests to
// keep the request setup small.
// testSSOSecret is the shared secret tests use to mint valid HMAC
// signatures. Production gets a 32-byte hex value from `outpost apps
// secret <name>`; tests don't care about entropy, only that classgo
// and the test stamp use the same value.
const testSSOSecret = "test-shared-secret-do-not-use-in-prod"

func withSSO(app *handlers.App, next http.Handler) http.Handler {
	on := true
	app.Outpost.SSO = &on
	app.Outpost.SSOSecret = testSSOSecret
	return app.OutpostSSO(next)
}

// signOutpostHeaders stamps X-Outpost-Identity-Sig + Ts on req so the
// classgo HMAC verifier accepts it. Mirrors the stamping outpost does
// in its proxy Director (see outpost internal/agent/apps.go).
func signOutpostHeaders(req *http.Request, secret string) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	payload := req.Header.Get("X-Periscope-User") + "\n" +
		req.Header.Get("X-Periscope-Role") + "\n" +
		req.Header.Get("X-Forwarded-Prefix") + "\n" +
		ts
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	req.Header.Set("X-Outpost-Identity-Sig", hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-Outpost-Identity-Ts", ts)
}

// TestOutpostSSO_DisabledIgnoresHeaders: when Outpost.SSO is off, the
// Remote-User header is a no-op even when X-Forwarded-Prefix is set.
// The downstream handler sees no session cookie injected.
func TestOutpostSSO_DisabledIgnoresHeaders(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	// Toggle stays at its zero value (false).
	var sawCookie string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawCookie = auth.GetSessionToken(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := app.OutpostSSO(next)

	req := httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("Remote-User", "carol@example.com")
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawCookie != "" {
		t.Errorf("session cookie was injected with SSO off: %q", sawCookie)
	}
}

// TestOutpostSSO_NoForwardedPrefixIgnoresHeaders is the spoof defense:
// a request that arrives directly on the LAN (no X-Forwarded-Prefix)
// must not be auto-logged-in even if Remote-User is set. Outpost
// already strips Remote-* on inbound requests it forwards, so the only
// way Remote-User without X-Forwarded-Prefix reaches classgo is a
// local attacker. We refuse.
func TestOutpostSSO_NoForwardedPrefixIgnoresHeaders(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	var sawCookie string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawCookie = auth.GetSessionToken(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/dashboard", nil)
	// No X-Forwarded-Prefix → request didn't come through the matrix
	// tunnel. Headers below should be ignored.
	req.Header.Set("Remote-User", "attacker@example.com")
	req.Header.Set("Remote-Email", "attacker@example.com")
	req.Header.Set("Remote-Groups", "admin")
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawCookie != "" {
		t.Errorf("spoof leaked a session: cookie=%q", sawCookie)
	}
}

// TestOutpostSSO_UserSessionCreated: SSO on + cloud-origin + known
// email → middleware mints a user session, sets it on the response,
// and injects it into the inbound request so the downstream handler
// sees it on this same request.
func TestOutpostSSO_UserSessionCreated(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "carol@example.com")
	req.Header.Set("X-Periscope-Role", "user")
	req.Header.Set("Remote-User", "carol@example.com")
	req.Header.Set("Remote-Email", "carol@example.com")
	req.Header.Set("Remote-Name", "Carol Diaz")
	req.Header.Set("Remote-Groups", "user")
	signOutpostHeaders(req, testSSOSecret)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if sess == nil {
		t.Fatal("downstream handler saw no session")
	}
	if sess.Role != "user" {
		t.Errorf("role=%q, want user", sess.Role)
	}
	if sess.UserType != "student" {
		t.Errorf("user_type=%q, want student (carol@example.com is S100)", sess.UserType)
	}
	if sess.EntityID != "S100" {
		t.Errorf("entity_id=%q, want S100", sess.EntityID)
	}
	// Set-Cookie on the response so the browser sends it back next time.
	gotCookie := false
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.SessionCookie && c.Value != "" {
			gotCookie = true
		}
	}
	if !gotCookie {
		t.Errorf("Set-Cookie missing on response: %v", w.Result().Cookies())
	}
}

// TestOutpostSSO_RemoteGroupsAdminNotTrusted: a cloudbox-stamped
// Remote-Groups=admin must NOT grant the admin role. cloudbox's HostShare
// model stamps "admin" on every sharee, so trusting it would make every
// shared user an app-admin. Admin comes solely from classgo's administrators
// list. A roster teacher who is NOT in that list logs in as a plain "user"
// (entity context kept; DisplayName falls back to the email local-part when
// the name is blank).
func TestOutpostSSO_RemoteGroupsAdminNotTrusted(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	if _, err := app.DB.Exec(
		"INSERT INTO teachers (id, first_name, last_name, email, active) VALUES (?, ?, ?, ?, 1)",
		"T55", "", "", "boss@example.com",
	); err != nil {
		t.Fatalf("seed teacher: %v", err)
	}
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/admin", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "boss@example.com")
	req.Header.Set("X-Periscope-Role", "admin")
	req.Header.Set("Remote-User", "boss@example.com")
	req.Header.Set("Remote-Groups", "admin")
	signOutpostHeaders(req, testSSOSecret)
	mw.ServeHTTP(httptest.NewRecorder(), req)

	if sess == nil {
		t.Fatal("no session")
	}
	if sess.Role != "user" {
		t.Errorf("role=%q, want user (Remote-Groups=admin must not grant admin)", sess.Role)
	}
	if sess.IsSuperAdmin {
		t.Errorf("must not be SuperAdmin")
	}
	if sess.Active().DisplayName != "boss" {
		t.Errorf("display_name=%q, want boss (email local-part fallback)", sess.Active().DisplayName)
	}
}

// TestOutpostSSO_UnknownEmailReturns403: a cloud-origin request with
// an email NOT in students/parents/teachers is rejected with 403. SSO
// is authentication only; authorization is the local roster (same
// model as the email+password login flow rejecting an unknown email).
// The downstream handler never runs.
func TestOutpostSSO_UnknownEmailReturns403(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	downstreamRan := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downstreamRan = true
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "ghost@nowhere.invalid")
	req.Header.Set("X-Periscope-Role", "user")
	req.Header.Set("Remote-User", "ghost@nowhere.invalid")
	req.Header.Set("Remote-Groups", "user")
	signOutpostHeaders(req, testSSOSecret)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)
	if downstreamRan {
		t.Errorf("downstream handler ran; SSO should reject unknown email before chaining")
	}
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
	if !strings.Contains(w.Body.String(), "ghost@nowhere.invalid") {
		t.Errorf("403 body does not include the rejected email; got:\n%s", w.Body.String())
	}
}

// TestOutpostSSO_RosterUserWithAdminGroupStaysUser: a roster teacher who is
// NOT in classgo's administrators list logs in as a plain "user" with full
// entity context, even though cloudbox stamped Remote-Groups=admin. The group
// is not trusted for authorization; the roster row supplies the identity.
func TestOutpostSSO_RosterUserWithAdminGroupStaysUser(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	// Seed a teacher whose email we'll also receive as Remote-User.
	if _, err := app.DB.Exec(
		"INSERT INTO teachers (id, first_name, last_name, email, active) VALUES (?, ?, ?, ?, 1)",
		"T42", "Daria", "Petrov", "daria@example.org",
	); err != nil {
		t.Fatalf("seed teacher: %v", err)
	}
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "daria@example.org")
	req.Header.Set("X-Periscope-Role", "admin")
	req.Header.Set("Remote-User", "daria@example.org")
	req.Header.Set("Remote-Groups", "admin")
	signOutpostHeaders(req, testSSOSecret)
	mw.ServeHTTP(httptest.NewRecorder(), req)

	if sess == nil {
		t.Fatalf("no session minted for roster user")
	}
	if sess.Role != "user" {
		t.Errorf("Role = %q, want %q (Remote-Groups=admin must not elevate a non-listed user)", sess.Role, "user")
	}
	if sess.EntityID != "T42" {
		t.Errorf("EntityID = %q, want %q (roster row backs the session)", sess.EntityID, "T42")
	}
	if sess.UserType != "teacher" {
		t.Errorf("UserType = %q, want %q", sess.UserType, "teacher")
	}
	if sess.Active().DisplayName != "Daria Petrov" {
		t.Errorf("DisplayName = %q, want %q", sess.Active().DisplayName, "Daria Petrov")
	}
}

// TestOutpostSSO_AnonymousCloudCallerStaysUnauthenticated: a cloud-origin
// request with a valid HMAC but no Remote-User (cloudbox didn't stamp
// identity, e.g. a require_login=false tile with an anonymous caller)
// must fall through unauthenticated. The earlier "mint cloudbox-visitor"
// path was retired because (a) the visitor session keyed user_preferences
// to a shared row that leaked favorites/recents across all anon visitors,
// and (b) it broke /logout: clearing the session was a no-op because the
// next request just re-minted a fresh visitor. With no session minted,
// HandleMobile / HandleHome render the login form and logout sticks.
// Set-Cookie must NOT be emitted on this path.
func TestOutpostSSO_AnonymousCloudCallerStaysUnauthenticated(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	// Note: no Remote-User, no X-Periscope-User, no Remote-Groups.
	signOutpostHeaders(req, testSSOSecret)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if sess != nil {
		t.Fatalf("anonymous cloud caller got a session %+v; expected no session", sess)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.SessionCookie {
			t.Errorf("Set-Cookie emitted for anonymous cloud caller: %+v", c)
		}
	}
}

// TestOutpostSSO_ReusesExistingSession: a request carrying the session the
// SSO path itself made for the same verified email is left alone (no extra
// cookie churn).
func TestOutpostSSO_ReusesExistingSession(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()

	var seenToken string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenToken = auth.GetSessionToken(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)
	mk := func() *http.Request {
		req := httptest.NewRequest("GET", "/dashboard", nil)
		req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
		req.Header.Set("X-Periscope-User", "carol@example.com")
		req.Header.Set("X-Periscope-Role", "user")
		req.Header.Set("Remote-User", "carol@example.com")
		signOutpostHeaders(req, testSSOSecret)
		return req
	}
	// The first signed request mints the session.
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, mk())
	tok := ""
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.SessionCookie {
			tok = c.Value
		}
	}
	if tok == "" {
		t.Fatal("first signed request minted no session")
	}

	req := mk()
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: tok})
	w = httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if seenToken != tok {
		t.Errorf("downstream saw token %q, want pre-existing %q", seenToken, tok)
	}
	// No Set-Cookie on the response when reusing.
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.SessionCookie {
			t.Errorf("Set-Cookie emitted for already-authenticated request: %+v", c)
		}
	}
	if sess, ok := app.Sessions.Get(tok); !ok || len(sess.Identities) != 1 {
		t.Errorf("session after reuse = %+v, want one identity", sess)
	}
}

// TestOutpostSSO_ReuseBoundToSSOPrincipal: a signed request reuses only an
// identity the SSO path made for that verified email. A session whose active
// identity came from a LAN login is never reused, even when its username
// equals the signed email (a Windows UPN can): the request is authorized
// afresh, and admin authority needs a configured administrator email.
func TestOutpostSSO_ReuseBoundToSSOPrincipal(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	// An administrator named by a UPN, with no email alias configured.
	app.Administrators = []models.Administrator{
		{Username: "Alice@Example.org", Role: "admin"},
	}
	for _, role := range []string{"admin", "superadmin"} {
		t.Run(role, func(t *testing.T) {
			// A LAN-made admin identity whose username equals the email.
			tok := app.Sessions.CreateWithDisplayName("alice@example.org", "admin", "", "", "Alice")
			if role == "superadmin" {
				app.Sessions.SetSuperAdmin(tok)
			}
			var sess *auth.Session
			reached := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached = true
				sess = app.GetSession(r)
				w.WriteHeader(http.StatusOK)
			})
			mw := withSSO(app, next)
			req := ssoAdminReq("alice@example.org")
			req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: tok})
			w := httptest.NewRecorder()
			mw.ServeHTTP(w, req)
			if reached || w.Code != http.StatusForbidden {
				t.Errorf("status=%d reached=%v session=%+v, want 403 before the handler", w.Code, reached, sess)
			}
		})
	}

	// With the email configured as an admin alias the signed request gets an
	// SSO admin identity of its own, never the LAN identity's superadmin.
	app.Administrators = []models.Administrator{
		{Username: "Alice@Example.org", Email: "alice@example.org", Role: "admin"},
	}
	tok := app.Sessions.CreateWithDisplayName("alice@example.org", "admin", "", "", "Alice")
	app.Sessions.SetSuperAdmin(tok)
	var sess *auth.Session
	mw := withSSO(app, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
	}))
	req := ssoAdminReq("alice@example.org")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: tok})
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sess == nil || sess.Role != "admin" || sess.IsSuperAdmin || sess.Active().SSOPrincipal != "alice@example.org" {
		t.Errorf("session = %+v, want an SSO admin identity without superadmin", sess)
	}
}

// TestOutpostSSO_SecretEmptyNoOps: when SSO is on but no SSOSecret has
// been pasted in yet (operator hasn't run `outpost apps secret`), the
// middleware must refuse to honor identity headers even with a valid
// X-Forwarded-Prefix and Remote-User. Otherwise a default-on SSO with
// no secret would be the spoof hole the secret was added to close.
func TestOutpostSSO_SecretEmptyNoOps(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	on := true
	app.Outpost.SSO = &on
	app.Outpost.SSOSecret = "" // bootstrap incomplete
	var sawSession bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawSession = app.GetSession(r) != nil
		w.WriteHeader(http.StatusOK)
	})
	mw := app.OutpostSSO(next)
	req := httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "carol@example.com")
	req.Header.Set("Remote-User", "carol@example.com")
	// Sign with *some* secret — the verifier should reject because the
	// configured secret is empty (constant-time compare on empty-key
	// HMAC would otherwise be deterministic).
	signOutpostHeaders(req, "any-key-not-the-empty-string")
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawSession {
		t.Errorf("middleware honored identity headers with empty SSOSecret")
	}
}

// TestOutpostSSO_BadSignatureRejected: a request with X-Forwarded-Prefix
// + Remote-User but signed with the WRONG secret (or no signature at
// all) is the LAN-spoof scenario. Middleware must fall through.
func TestOutpostSSO_BadSignatureRejected(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	var sawSession bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawSession = app.GetSession(r) != nil
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	// (a) No signature at all.
	req := httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("Remote-User", "carol@example.com")
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawSession {
		t.Errorf("unsigned request was honored")
	}

	// (b) Wrong secret.
	sawSession = false
	req = httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "carol@example.com")
	req.Header.Set("Remote-User", "carol@example.com")
	signOutpostHeaders(req, "wrong-key")
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawSession {
		t.Errorf("request signed with wrong key was honored")
	}
}

// TestOutpostSSO_StaleSignatureRejected: a valid signature with a
// timestamp outside the 60s skew window is refused (replay defense).
func TestOutpostSSO_StaleSignatureRejected(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	var sawSession bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawSession = app.GetSession(r) != nil
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)

	req := httptest.NewRequest("GET", "/dashboard", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("X-Periscope-User", "carol@example.com")
	req.Header.Set("Remote-User", "carol@example.com")
	// Hand-craft a signature with a 10-minute-old timestamp. Re-sign so
	// the HMAC itself is otherwise valid; only the staleness should
	// trip the gate.
	stale := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	payload := req.Header.Get("X-Periscope-User") + "\n" +
		req.Header.Get("X-Periscope-Role") + "\n" +
		req.Header.Get("X-Forwarded-Prefix") + "\n" +
		stale
	mac := hmac.New(sha256.New, []byte(testSSOSecret))
	mac.Write([]byte(payload))
	req.Header.Set("X-Outpost-Identity-Sig", hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-Outpost-Identity-Ts", stale)
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawSession {
		t.Errorf("stale signature was honored (replay window broken)")
	}
}

// fakeOutpost stands in for the local outpost relay. Captures every
// inbound request so the provisioning tests can assert payloads.
type fakeOutpost struct {
	mu       sync.Mutex
	posts    int32
	deletes  int32
	lastPath string
	lastBody string
	lastAuth string
	status   int
	srv      *httptest.Server
}

func newFakeOutpost() *fakeOutpost {
	f := &fakeOutpost{status: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("/_periscope/apps/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.lastPath = r.URL.Path
		f.lastAuth = r.Header.Get("Authorization")
		if r.Method == http.MethodPost {
			atomic.AddInt32(&f.posts, 1)
			b, _ := io.ReadAll(r.Body)
			f.lastBody = string(b)
		} else if r.Method == http.MethodDelete {
			atomic.AddInt32(&f.deletes, 1)
		}
		status := f.status
		f.mu.Unlock()
		w.WriteHeader(status)
	})
	f.srv = httptest.NewServer(mux)
	return f
}

func (f *fakeOutpost) close() { f.srv.Close() }

func (f *fakeOutpost) wait(t *testing.T, want int32, getter func() int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if getter() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for outpost relay count to reach %d (got %d)",
		want, getter())
}

// TestProvisionUser_NoOpWhenUnwired: with Outpost config zeroed, the
// push is a no-op — no goroutine fires.
func TestProvisionUser_NoOpWhenUnwired(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	// Outpost.AdminURL + Token left empty.
	fake := newFakeOutpost()
	defer fake.close()
	app.SetOutpostClient(fake.srv.Client())

	app.ProvisionUser("alice@example.com", "Alice", "user")
	// Give a stray goroutine a moment to fire — there shouldn't be one,
	// but if there were, this assertion would catch it.
	time.Sleep(50 * time.Millisecond)
	if got := atomic.LoadInt32(&fake.posts); got != 0 {
		t.Errorf("unwired ProvisionUser hit outpost %d times", got)
	}
}

// TestProvisionUser_PushesToOutpost: when Outpost is wired, the user
// payload (email lowercased, name, role) lands at outpost's relay
// with the bearer token attached.
func TestProvisionUser_PushesToOutpost(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	fake := newFakeOutpost()
	defer fake.close()
	app.SetOutpostClient(fake.srv.Client())
	off := false
	app.Outpost = models.OutpostConfig{
		SSO:               &off, // not exercised in this test
		AdminURL:          fake.srv.URL,
		AppName:           "classgo",
		ProvisioningToken: "test-bearer",
	}

	app.ProvisionUser("  Alice@example.com  ", "Alice", "user")
	fake.wait(t, 1, func() int32 { return atomic.LoadInt32(&fake.posts) })

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.lastPath != "/_periscope/apps/classgo/users" {
		t.Errorf("path = %q, want /_periscope/apps/classgo/users", fake.lastPath)
	}
	if fake.lastAuth != "Bearer test-bearer" {
		t.Errorf("auth = %q, want Bearer test-bearer", fake.lastAuth)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(fake.lastBody), &got); err != nil {
		t.Fatalf("body not JSON: %v (%q)", err, fake.lastBody)
	}
	if got["email"] != "alice@example.com" {
		t.Errorf("email = %v, want alice@example.com (trimmed+lowered)", got["email"])
	}
	if got["name"] != "Alice" {
		t.Errorf("name = %v, want Alice", got["name"])
	}
	if got["role"] != "user" {
		t.Errorf("role = %v, want user", got["role"])
	}
}

// TestProvisionRemoveUser_DeletesByEmail: ProvisionRemoveUser hits the
// per-email DELETE path.
func TestProvisionRemoveUser_DeletesByEmail(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	fake := newFakeOutpost()
	defer fake.close()
	app.SetOutpostClient(fake.srv.Client())
	app.Outpost = models.OutpostConfig{
		AdminURL:          fake.srv.URL,
		AppName:           "classgo",
		ProvisioningToken: "test-bearer",
	}

	app.ProvisionRemoveUser("alice@example.com")
	fake.wait(t, 1, func() int32 { return atomic.LoadInt32(&fake.deletes) })

	fake.mu.Lock()
	defer fake.mu.Unlock()
	// net/http decodes %40 → @ in r.URL.Path; either form on the wire
	// reaches the server as the decoded path.
	if !strings.HasSuffix(fake.lastPath, "/users/alice@example.com") {
		t.Errorf("delete path = %q, want suffix /users/alice@example.com", fake.lastPath)
	}
}

// TestProvisionUser_EmptyEmailIsNoOp: pushing an empty email does not
// hit outpost (entities without emails — common during signup-by-name
// — would otherwise generate noisy 400s).
func TestProvisionUser_EmptyEmailIsNoOp(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	fake := newFakeOutpost()
	defer fake.close()
	app.SetOutpostClient(fake.srv.Client())
	app.Outpost = models.OutpostConfig{
		AdminURL:          fake.srv.URL,
		ProvisioningToken: "test-bearer",
	}

	app.ProvisionUser("   ", "Anon", "user")
	time.Sleep(50 * time.Millisecond)
	if got := atomic.LoadInt32(&fake.posts); got != 0 {
		t.Errorf("empty email hit outpost %d times", got)
	}
}

// TestProvisionUser_OutpostUnreachableDoesNotBlock: a failing outpost
// must not block the caller. We point the client at a closed server
// and confirm the goroutine completes without panicking.
func TestProvisionUser_OutpostUnreachableDoesNotBlock(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	// Spin up a server and immediately close it; the address is now
	// connection-refused-able.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	closedURL := srv.URL
	srv.Close()
	app.Outpost = models.OutpostConfig{
		AdminURL:          closedURL,
		AppName:           "classgo",
		ProvisioningToken: "tk",
	}
	app.SetOutpostClient(&http.Client{Timeout: 200 * time.Millisecond})

	// Should return promptly and not panic. The goroutine will fail
	// to dial; we just want to make sure the API surface is safe.
	app.ProvisionUser("alice@example.com", "Alice", "user")
	time.Sleep(300 * time.Millisecond)
	// (No assertion beyond not panicking — log noise is expected.)
}

// TestPrefixPath covers the four cases that matter for JSON redirect
// fields returned by login/account handlers: cloud-routed request
// (X-Forwarded-Prefix set), direct LAN request (no prefix), root-only
// prefix, and an input that's already absolute.
func TestPrefixPath(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		input  string
		want   string
	}{
		{"cloud-prefixed", "/h/classroom/app/lern", "/home", "/h/classroom/app/lern/home"},
		{"trailing slash trimmed", "/h/classroom/app/lern/", "/home", "/h/classroom/app/lern/home"},
		{"no prefix → unchanged", "", "/home", "/home"},
		{"root-only prefix → unchanged", "/", "/home", "/home"},
		{"input missing leading slash", "/h/x/app/y", "home", "/h/x/app/y/home"},
		{"deep path preserved", "/h/x/app/y", "/admin/export/csv", "/h/x/app/y/admin/export/csv"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/whatever", nil)
			if tc.prefix != "" {
				req.Header.Set("X-Forwarded-Prefix", tc.prefix)
			}
			if got := handlers.PrefixPath(req, tc.input); got != tc.want {
				t.Errorf("PrefixPath(%q, %q) = %q, want %q", tc.prefix, tc.input, got, tc.want)
			}
		})
	}
}

// --- Email-aliased admin login over the cloud tunnel ---------------------
//
// An administrators[] entry may carry an optional email. When a cloud-origin
// SSO request presents that email, classgo grants the admin role even if the
// email isn't in the student/parent/teacher roster — but superadmin is never
// granted over the tunnel.

// ssoAdminReq builds a signed cloud-origin request carrying the given email.
func ssoAdminReq(email string) *http.Request {
	req := httptest.NewRequest("GET", "/admin", nil)
	req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
	req.Header.Set("Remote-User", email)
	req.Header.Set("X-Periscope-User", email)
	signOutpostHeaders(req, testSSOSecret)
	return req
}

// TestOutpostSSO_AdminByEmailInConfig: an admin email in config (NOT in the
// roster) yields an admin session over the cloud tunnel, never superadmin.
func TestOutpostSSO_AdminByEmailInConfig(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{
		{Username: "alice", Email: "alice@example.org", Role: "admin"},
	}
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)
	mw.ServeHTTP(httptest.NewRecorder(), ssoAdminReq("alice@example.org"))

	if sess == nil {
		t.Fatal("no session minted for admin email")
	}
	if sess.Role != "admin" {
		t.Errorf("role=%q, want admin", sess.Role)
	}
	if sess.IsSuperAdmin {
		t.Error("email admin must not be SuperAdmin")
	}
	if sess.Active().Username != "alice" {
		t.Errorf("username=%q, want alice (admin's configured username)", sess.Active().Username)
	}
}

// TestOutpostSSO_SuperadminEmailBarredFromCloud: a superadmin email in config
// that is NOT a roster entity is rejected (403) over the cloud tunnel — the
// superadmin tier never logs in from the cloud.
func TestOutpostSSO_SuperadminEmailBarredFromCloud(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{
		{Username: "root", Email: "root@example.org", Role: "superadmin"},
	}
	downstreamRan := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downstreamRan = true
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, ssoAdminReq("root@example.org"))

	if downstreamRan {
		t.Error("downstream ran; superadmin email must be barred from cloud")
	}
	if w.Code != http.StatusForbidden {
		t.Errorf("status=%d, want 403", w.Code)
	}
}

// TestOutpostSSO_SuperadminEmailWithRosterNotElevated: a superadmin email that
// IS also a roster entity logs in as a plain user (entity context kept), never
// elevated to admin/superadmin over the cloud.
func TestOutpostSSO_SuperadminEmailWithRosterNotElevated(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{
		{Username: "tina", Email: "tina@example.com", Role: "superadmin"},
	}
	// tina@example.com is seeded as teacher T100 by setupOutpostTest.
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)
	mw.ServeHTTP(httptest.NewRecorder(), ssoAdminReq("tina@example.com"))

	if sess == nil {
		t.Fatal("no session minted")
	}
	if sess.Role != "user" {
		t.Errorf("role=%q, want user (superadmin not elevated over cloud)", sess.Role)
	}
	if sess.IsSuperAdmin {
		t.Error("must not be SuperAdmin over cloud")
	}
	if sess.EntityID != "T100" {
		t.Errorf("entity_id=%q, want T100 (roster context kept)", sess.EntityID)
	}
}

// TestOutpostSSO_AdminEmailNoPrefixIgnored: the admin email only counts on a
// cloud-origin request. Without X-Forwarded-Prefix (LAN spoof), it's ignored.
func TestOutpostSSO_AdminEmailNoPrefixIgnored(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{
		{Username: "alice", Email: "alice@example.org", Role: "admin"},
	}
	var sawCookie string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawCookie = auth.GetSessionToken(r)
		w.WriteHeader(http.StatusOK)
	})
	mw := withSSO(app, next)
	req := httptest.NewRequest("GET", "/admin", nil)
	req.Header.Set("Remote-User", "alice@example.org") // no X-Forwarded-Prefix
	mw.ServeHTTP(httptest.NewRecorder(), req)
	if sawCookie != "" {
		t.Errorf("LAN request honored admin email header: cookie=%q", sawCookie)
	}
}

// TestOutpostSSO_MultipleSecrets verifies the comma-separated sso_secret list:
// a request signed with ANY configured secret is accepted (so one classgo can
// front multiple outpost tiles), and a request signed with none is rejected.
func TestOutpostSSO_MultipleSecrets(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	on := true
	app.Outpost.SSO = &on
	// Two tile secrets; the real signer is the second one.
	app.Outpost.SSOSecret = "0000000000000000000000000000000000000000000000000000000000000000," + testSSOSecret

	mk := func(signWith string) *http.Request {
		req := httptest.NewRequest("GET", "/dashboard", nil)
		req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
		req.Header.Set("Remote-User", "carol@example.com")
		req.Header.Set("X-Periscope-User", "carol@example.com")
		signOutpostHeaders(req, signWith)
		return req
	}
	run := func(req *http.Request) *auth.Session {
		var sess *auth.Session
		app.OutpostSSO(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess = app.GetSession(r)
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(httptest.NewRecorder(), req)
		return sess
	}

	if sess := run(mk(testSSOSecret)); sess == nil || sess.EntityID != "S100" {
		t.Errorf("request signed with a listed secret should authenticate; got %+v", sess)
	}
	if sess := run(mk("ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")); sess != nil {
		t.Errorf("request signed with an unlisted secret must be rejected; got %+v", sess)
	}
}

// TestOutpostSSO_AdminMatchesConfiguredEmailOnly: over the cloud tunnel an
// administrator is recognised only by the email configured for it. A signed
// email whose local part equals an administrator's username is not that
// administrator: with no roster entity it is refused with 403.
func TestOutpostSSO_AdminMatchesConfiguredEmailOnly(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{
		{Username: "alice", Email: "alice@example.org", Role: "admin"},
		{Username: "bob", Role: "admin"},
	}
	for _, email := range []string{"alice@other.example", "bob@example.org"} {
		downstreamRan := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			downstreamRan = true
			w.WriteHeader(http.StatusOK)
		})
		w := httptest.NewRecorder()
		withSSO(app, next).ServeHTTP(w, ssoAdminReq(email))
		if downstreamRan || w.Code != http.StatusForbidden {
			t.Errorf("%s: status=%d downstream=%v, want 403 and no session", email, w.Code, downstreamRan)
		}
	}
	// The configured email, in any letter case, still gets the admin session.
	var sess *auth.Session
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess = app.GetSession(r)
		w.WriteHeader(http.StatusOK)
	})
	withSSO(app, next).ServeHTTP(httptest.NewRecorder(), ssoAdminReq("Alice@Example.org"))
	if sess == nil || sess.Role != "admin" || sess.Active().Username != "alice" {
		t.Fatalf("configured email: session=%+v, want admin alice", sess)
	}
}

// TestOutpostSSO_IdentityFromSignedHeaderOnly: the SSO identity is the signed
// X-Periscope-User. A Remote-User that equals it (in any letter case) is
// accepted; one that differs, or one sent without a signed X-Periscope-User,
// is refused with 403 and no session.
func TestOutpostSSO_IdentityFromSignedHeaderOnly(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	mk := func(periscope, remote string) *http.Request {
		req := httptest.NewRequest("GET", "/dashboard", nil)
		req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
		if periscope != "" {
			req.Header.Set("X-Periscope-User", periscope)
		}
		if remote != "" {
			req.Header.Set("Remote-User", remote)
		}
		signOutpostHeaders(req, testSSOSecret)
		return req
	}
	run := func(req *http.Request) (int, *auth.Session) {
		var sess *auth.Session
		w := httptest.NewRecorder()
		withSSO(app, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess = app.GetSession(r)
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(w, req)
		return w.Code, sess
	}

	for _, tc := range []struct{ periscope, remote string }{
		{"carol@example.com", ""},
		{"carol@example.com", "carol@example.com"},
		{"carol@example.com", "Carol@Example.com"},
	} {
		if code, sess := run(mk(tc.periscope, tc.remote)); code != http.StatusOK || sess == nil || sess.EntityID != "S100" {
			t.Errorf("signed %q with Remote-User %q: status=%d session=%+v, want 200 S100", tc.periscope, tc.remote, code, sess)
		}
	}
	for _, tc := range []struct{ periscope, remote string }{
		{"carol@example.com", "tina@example.com"},
		{"", "carol@example.com"},
	} {
		if code, sess := run(mk(tc.periscope, tc.remote)); code != http.StatusForbidden || sess != nil {
			t.Errorf("signed %q with Remote-User %q: status=%d session=%+v, want 403 and no session", tc.periscope, tc.remote, code, sess)
		}
	}
	// A Remote-User that is present must be exactly one value equal to the
	// signed identity: empty, blank, repeated (even with equal values) and a
	// conflicting second value are refused with 403 and no session.
	for name, values := range map[string][]string{
		"empty":             {""},
		"blank":             {"   "},
		"repeated":          {"carol@example.com", "carol@example.com"},
		"conflicting":       {"carol@example.com", "tina@example.com"},
		"conflicting first": {"tina@example.com", "carol@example.com"},
	} {
		req := mk("carol@example.com", "")
		req.Header[http.CanonicalHeaderKey("Remote-User")] = values
		if code, sess := run(req); code != http.StatusForbidden || sess != nil {
			t.Errorf("Remote-User %s %q: status=%d session=%+v, want 403 and no session", name, values, code, sess)
		}
	}
}

// TestClientIP_TrustsForwardedOnlyOnSignedRequest: X-Forwarded-For and
// X-Real-IP name the client only on a request whose Outpost signature the
// OutpostSSO middleware verified; every other request — LAN-direct, from a
// loopback peer or not, unsigned or badly signed — gets the socket peer. The
// login lockout and the check-in audit see the same address.
func TestClientIP_TrustsForwardedOnlyOnSignedRequest(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	var got string
	mw := withSSO(app, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = handlers.ClientIP(r)
	}))
	const (
		none = iota
		signed
		badSig
		unsignedCloud
	)
	tests := []struct {
		name, remote, xff, xri string
		mode                   int
		want                   string
	}{
		{"LAN peer, no headers", "192.0.2.7:5000", "", "", none, "192.0.2.7"},
		{"LAN peer ignores X-Forwarded-For", "192.0.2.7:5000", "203.0.113.9", "", none, "192.0.2.7"},
		{"LAN peer ignores X-Real-IP", "192.0.2.7:5000", "", "203.0.113.9", none, "192.0.2.7"},
		{"IPv6 LAN peer ignores headers", "[2001:db8::7]:5000", "203.0.113.9", "", none, "2001:db8::7"},
		{"loopback peer, unsigned, ignores X-Forwarded-For", "127.0.0.1:5000", "203.0.113.9", "", none, "127.0.0.1"},
		{"loopback peer, unsigned, ignores X-Real-IP", "127.0.0.1:5000", "", "203.0.113.9", none, "127.0.0.1"},
		{"IPv6 loopback peer, unsigned, ignores headers", "[::1]:5000", "203.0.113.9", "", none, "::1"},
		{"loopback peer, cloud prefix without signature", "127.0.0.1:5000", "203.0.113.9", "", unsignedCloud, "127.0.0.1"},
		{"loopback peer, bad signature", "127.0.0.1:5000", "203.0.113.9", "", badSig, "127.0.0.1"},
		{"signed, X-Forwarded-For", "127.0.0.1:5000", "203.0.113.9", "", signed, "203.0.113.9"},
		{"signed, first X-Forwarded-For entry", "127.0.0.1:5000", "203.0.113.9, 198.51.100.1", "", signed, "203.0.113.9"},
		{"signed, X-Real-IP", "127.0.0.1:5000", "", "203.0.113.9", signed, "203.0.113.9"},
		{"signed, no headers", "127.0.0.1:5000", "", "", signed, "127.0.0.1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.xri != "" {
				req.Header.Set("X-Real-IP", tc.xri)
			}
			switch tc.mode {
			case signed:
				req.Header.Set("X-Forwarded-Prefix", "/cloud")
				signOutpostHeaders(req, testSSOSecret)
			case badSig:
				req.Header.Set("X-Forwarded-Prefix", "/cloud")
				signOutpostHeaders(req, "another-secret")
			case unsignedCloud:
				req.Header.Set("X-Forwarded-Prefix", "/cloud")
			}
			got = ""
			mw.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
			// Called directly, without the middleware, nothing is verified.
			if direct := handlers.ClientIP(req); tc.mode == signed && tc.xff+tc.xri != "" && direct == tc.want {
				t.Errorf("ClientIP without the middleware = %q, want the socket peer", direct)
			}
		})
	}

	// The login lockout: five failures from a loopback peer naming an
	// address in X-Forwarded-For, unsigned, lock the peer's address, so a
	// sixth with another forwarded address is still locked.
	login := app.OutpostSSO(http.HandlerFunc(app.HandleLoginAPI))
	attempt := func(xff string, sign bool) int {
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"action":"login","email":"carol@example.com","password":"wrong"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:5000"
		req.Header.Set("X-Forwarded-For", xff)
		if sign {
			req.Header.Set("X-Forwarded-Prefix", "/cloud")
			signOutpostHeaders(req, testSSOSecret)
		}
		w := httptest.NewRecorder()
		login.ServeHTTP(w, req)
		return w.Code
	}
	app.LoginLimiter = handlers.NewLoginLimiter()
	for i := 0; i < 5; i++ {
		attempt("198.51.100."+strconv.Itoa(i+1), false)
	}
	if code := attempt("198.51.100.99", false); code != http.StatusTooManyRequests {
		t.Errorf("unsigned attempt with a new forwarded address after five failures: %d, want 429", code)
	}
	// Signed requests count by the forwarded address: another client
	// address behind Outpost is not locked by one client's failures.
	app.LoginLimiter = handlers.NewLoginLimiter()
	for i := 0; i < 5; i++ {
		attempt("203.0.113.1", true)
	}
	if code := attempt("203.0.113.1", true); code != http.StatusTooManyRequests {
		t.Errorf("signed attempt from the locked forwarded address: %d, want 429", code)
	}
	if code := attempt("203.0.113.2", true); code != http.StatusUnauthorized {
		t.Errorf("signed attempt from another forwarded address: %d, want 401", code)
	}

	// The check-in audit of a LAN-direct check-in from a loopback peer
	// records the peer, whatever X-Forwarded-For says.
	app.PinMode = "off"
	checkinH := app.OutpostSSO(http.HandlerFunc(app.HandleCheckIn))
	req := httptest.NewRequest(http.MethodPost, "/api/checkin", strings.NewReader(`{"student_name":"Carol Diaz","student_id":"S100","device_type":"mobile"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	w := httptest.NewRecorder()
	checkinH.ServeHTTP(w, req)
	var auditIP string
	if err := app.DB.QueryRow("SELECT client_ip FROM checkin_audit WHERE student_id = 'S100' ORDER BY id DESC LIMIT 1").Scan(&auditIP); err != nil {
		t.Fatalf("no check-in audit row (status %d: %s): %v", w.Code, w.Body.String(), err)
	}
	if auditIP != "127.0.0.1" {
		t.Errorf("check-in audit client_ip = %q, want the socket peer 127.0.0.1", auditIP)
	}
}

// TestOutpostSSO_DisplayNameIgnoresRemoteName: the unsigned Remote-Name
// never sets the session's display name. A roster email gets the roster name;
// an administrator known only by email gets the verified email's local part.
func TestOutpostSSO_DisplayNameIgnoresRemoteName(t *testing.T) {
	app, cleanup := setupOutpostTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{{Username: "boss", Email: "boss.admin@example.org", Role: "admin"}}

	for _, tc := range []struct{ email, want string }{
		{"carol@example.com", "Carol Diaz"},
		{"boss.admin@example.org", "boss.admin"},
	} {
		var sess *auth.Session
		req := httptest.NewRequest("GET", "/dashboard", nil)
		req.Header.Set("X-Forwarded-Prefix", "/h/myhost/app/classgo")
		req.Header.Set("X-Periscope-User", tc.email)
		req.Header.Set("Remote-User", tc.email)
		req.Header.Set("Remote-Name", "Mallory Forged")
		signOutpostHeaders(req, testSSOSecret)
		withSSO(app, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess = app.GetSession(r)
		})).ServeHTTP(httptest.NewRecorder(), req)
		if sess == nil {
			t.Fatalf("%s: no session", tc.email)
		}
		if got := sess.Active().DisplayName; got != tc.want {
			t.Errorf("%s: display name %q, want %q (Remote-Name must be ignored)", tc.email, got, tc.want)
		}
	}
}
