package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"classgo/internal/auth"
)

// Identity headers stamped by outpost on requests that came through the
// matrix tunnel. Outpost
// guarantees these are only set when X-Forwarded-Prefix is also present
// AND the per-app TrustCloudIdentity toggle is on. Direct LAN/loopback
// requests have them stripped on outpost's outbound proxy, so a local
// attacker who reaches classgo through outpost can't forge identity.
// For attackers who bypass outpost (direct LAN hit on classgo's port),
// the HMAC verification below is the load-bearing defense: only outpost
// has the shared SSOSecret, so signatures can't be forged.
const (
	headerForwardedPrefix = "X-Forwarded-Prefix"
	headerRemoteUser      = "Remote-User"
	headerRemoteEmail     = "Remote-Email"
	headerPeriscopeUser   = "X-Periscope-User"
	headerPeriscopeRole   = "X-Periscope-Role"
	headerOutpostSig      = "X-Outpost-Identity-Sig"
	headerOutpostTs       = "X-Outpost-Identity-Ts"
)

// outpostIdentityClockSkew is the absolute drift we tolerate between
// outpost's clock (when it stamped X-Outpost-Identity-Ts) and ours. 60s
// is loose enough to survive NTP wobble between two hosts on the same
// LAN (or even the same host) without making replay windows
// meaningful.
const outpostIdentityClockSkew = 60 * time.Second

// outpostVerifiedKey marks, on the request context, a request whose Outpost
// signature OutpostSSO verified.
type outpostVerifiedKey struct{}

// outpostVerified reports whether OutpostSSO verified this request's Outpost
// signature.
func outpostVerified(r *http.Request) bool {
	v, _ := r.Context().Value(outpostVerifiedKey{}).(bool)
	return v
}

// verifyOutpostSignature returns true when X-Outpost-Identity-Sig
// validates against the shared SSOSecret over the canonical payload
// (user || role || prefix || timestamp) and the timestamp is within
// outpostIdentityClockSkew of now. Returns false when any input is
// missing, the timestamp is unparseable or stale, or the HMAC doesn't
// match. Constant-time compare prevents timing oracles on the secret.
// verifyOutpostSignatureAny reports whether the request's signature validates
// against ANY of the configured secrets. Outpost signs with a per-app
// (per-tile) secret, so a classgo instance fronting multiple tiles must accept
// each tile's secret. Returns false when the list is empty.
func verifyOutpostSignatureAny(r *http.Request, secrets []string) bool {
	for _, s := range secrets {
		if verifyOutpostSignature(r, s) {
			return true
		}
	}
	return false
}

func verifyOutpostSignature(r *http.Request, secret string) bool {
	if secret == "" {
		return false
	}
	sig := strings.TrimSpace(r.Header.Get(headerOutpostSig))
	tsStr := strings.TrimSpace(r.Header.Get(headerOutpostTs))
	if sig == "" || tsStr == "" {
		return false
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return false
	}
	drift := time.Since(time.Unix(ts, 0))
	if drift < 0 {
		drift = -drift
	}
	if drift > outpostIdentityClockSkew {
		return false
	}
	payload := r.Header.Get(headerPeriscopeUser) + "\n" +
		r.Header.Get(headerPeriscopeRole) + "\n" +
		r.Header.Get(headerForwardedPrefix) + "\n" +
		tsStr
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	expected := hex.EncodeToString(mac.Sum(nil))
	// Constant-time compare. Pre-decode both sides via the same hex
	// path so a length mismatch (which hmac.Equal would still
	// short-circuit on) doesn't leak via timing.
	got, derr := hex.DecodeString(sig)
	if derr != nil {
		return false
	}
	want, derr := hex.DecodeString(expected)
	if derr != nil {
		return false
	}
	return hmac.Equal(got, want)
}

// OutpostSSO returns middleware that auto-logs-in cloudbox-authenticated
// callers when classgo is fronted by outpost. The contract:
//
//  1. Default on (Config.Outpost.SSO defaults to true via SSOOn()).
//     Safe to default on because step 2's HMAC verification refuses
//     identity headers without a valid outpost-minted signature, and
//     when Outpost.SSOSecret is empty (operator hasn't bootstrapped
//     yet) the middleware short-circuits to the existing classgo auth.
//  2. HMAC gate: the inbound request must carry X-Outpost-Identity-Sig
//     and X-Outpost-Identity-Ts. The signature must validate against
//     the configured SSOSecret over (user || role || prefix || ts),
//     and ts must be within 60s of now. A LAN attacker without the
//     secret can't forge a valid signature even if they set Remote-*
//     and X-Forwarded-Prefix directly.
//  3. If the request's session is valid and its active identity carries
//     an SSO principal (auth.Identity.SSOPrincipal, set only by this
//     path) equal to the verified email, the middleware is a no-op —
//     avoids minting a new session on every request. An identity made
//     any other way (a LAN login, the switcher) is never reused, whatever
//     its username or email.
//  4. Otherwise, authorizes the signed email (X-Periscope-User) against
//     classgo's own records: a student/parent/teacher with that email
//     gets a "user" session with the detected user_type; an email
//     configured on an `admin` entry of the administrators list
//     (resolveAdminByEmail, never a username match) gets an "admin"
//     session. Proxy-stamped group or role headers grant nothing.
//     SuperAdmin is never granted via SSO: it is LAN-only, from the
//     OS-password login.
//  5. A signed email that is neither in the roster nor a configured
//     admin email gets a 403 page ("ask your administrator to add you
//     first"; cloudbox's bottom-up provisioning is the cure). A signed
//     request with no email, or one under the logout marker, continues as
//     anonymous: its session cookie is dropped and it reaches classgo's
//     own login form.
//
// Implementation note: the freshly-minted session cookie is set on the
// response AND injected into the inbound request (via AddCookie) so
// downstream RequireAuth / RequireAdmin see it on this same request,
// not just on the next one.
func (a *App) OutpostSSO(next http.Handler) http.Handler {
	if !a.Outpost.SSOOn() {
		return next
	}
	secrets := a.Outpost.SSOSecrets()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Cloud-origin gate: only honor identity headers when X-Forwarded-Prefix
		// is present. Outpost stamps it on every cloud-tunnel request.
		if r.Header.Get(headerForwardedPrefix) == "" {
			next.ServeHTTP(w, r)
			return
		}
		// HMAC gate: refuse any identity claim without a valid outpost
		// signature. Two early-outs:
		//   - secret empty: bootstrap incomplete, no way to verify, so
		//     don't honor the headers at all. main.go logs the hint on
		//     startup; per-request log would spam.
		//   - signature missing/invalid/stale: same — the headers might
		//     be a LAN spoof.
		// Either way fall through to existing classgo auth.
		if !verifyOutpostSignatureAny(r, secrets) {
			next.ServeHTTP(w, r)
			return
		}
		// The signature is good: mark the request so ClientIP may read the
		// address Outpost forwarded.
		r = r.WithContext(context.WithValue(r.Context(), outpostVerifiedKey{}, true))
		// The identity is the signed X-Periscope-User only. Outpost strips
		// every inbound identity header and stamps Remote-User equal to
		// X-Periscope-User, so a Remote-User that is present must be exactly
		// one value equal to it (in any letter case); an empty, repeated or
		// differing Remote-User did not come from Outpost: refuse. This runs
		// before the logout marker is honoured, so the marker never lets an
		// inconsistent request through.
		email := strings.ToLower(strings.TrimSpace(r.Header.Get(headerPeriscopeUser)))
		if !remoteUserMatches(r.Header, email) {
			log.Printf("outpost SSO: refused — Remote-User is not exactly the signed X-Periscope-User")
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		// Honor an in-progress logout. HandleLogout sets a short-lived marker
		// cookie because, on the cloud tunnel, the trusted headers are present
		// on every request — without this we'd re-mint a session immediately
		// and the user could never log out. While the marker is present, fall
		// through unauthenticated so the redirect chain settles on the login
		// form; the marker self-expires so the next deliberate visit logs in.
		// The request continues as anonymous: any session cookie it carries
		// is dropped, so no other session (a LAN login, say) supplies
		// authority to a signed request during the logout window.
		if auth.LogoutRequested(r) {
			stripSessionCookie(r)
			next.ServeHTTP(w, r)
			return
		}
		// The signed role, logged for diagnostics only; it never grants a
		// role (authorization is classgo's roster and administrators list).
		signedRole := strings.ToLower(strings.TrimSpace(r.Header.Get(headerPeriscopeRole)))

		// Already-authenticated short-circuit. If the caller's active
		// identity was itself made by this SSO path for the same verified
		// email (its SSO principal), leave it alone — cheap and avoids
		// cookie churn. An identity made any other way (a LAN login, the
		// switcher) is never reused here, whatever its username, so the
		// authority of a signed request always comes from the checks
		// below: the roster, or a configured administrator email.
		if token := auth.GetSessionToken(r); token != "" && email != "" {
			if sess, ok := a.Sessions.Get(token); ok {
				if p := sess.Active().SSOPrincipal; p != "" && strings.EqualFold(p, email) {
					next.ServeHTTP(w, r)
					return
				}
			}
		}

		// Authorization model: cloudbox SSO is authentication only.
		// Authorization (who counts as a user of *this* classgo
		// install) lives in the local roster, exactly like the local
		// email+password login flow, plus classgo's own administrators
		// list. Four branches:
		//
		//   email == "" → anonymous cloud caller. No identity to
		//     authorize against; fall through unauthenticated so
		//     HandleMobile / HandleHome render the login form
		//     (entry.html). Minting a synthetic "cloudbox-visitor"
		//     session here used to land them on a kiosk-style
		//     dashboard, but that dashboard surfaces server-side
		//     user_preferences keyed by Username — and every anon
		//     visitor shared the same row, leaking favorites/recents
		//     across visitors. It also broke logout: clearing the
		//     session was a no-op because the next request just
		//     re-minted a fresh visitor. Show the login form
		//     instead. (LAN-direct kiosk callers never reach this
		//     middleware — they're cut off at the X-Forwarded-Prefix
		//     gate above — so kiosk UX is unaffected.)
		//
		//   email != "" + roster miss + configured admin email → an
		//     admin session under that administrators entry's
		//     username. The email must equal the entry's configured
		//     email (resolveAdminByEmail, any letter case, never a
		//     username match), and the entry's role must be "admin":
		//     a "superadmin" email is never elevated over the cloud
		//     and, with no roster entity, gets the 403 below.
		//
		//   email != "" + roster miss + no admin email → 403. SSO
		//     vouched for an identity that this install doesn't know.
		//     Same outcome local login gives an unknown email:
		//     rejected. Renders a friendly HTML page explaining what
		//     to do (contact the operator to be added) rather than a
		//     bare "Forbidden".
		//
		//   email != "" + roster hit → mint a session with the
		//     entity's EntityID/UserType/DisplayName, exactly as
		//     local login would. Admin is granted ONLY when the email
		//     is also a configured email of an "admin" entry in
		//     classgo's own administrators list (resolveAdminByEmail)
		//     — classgo is the authority for who is an admin. No
		//     proxy-stamped group or role header is read for this:
		//     cloudbox's HostShare model stamps "admin" on every
		//     sharee, so trusting it would make every shared user an
		//     app-admin.
		if email == "" {
			// Anonymous: drop any session cookie so no other session
			// supplies authority to this signed request.
			stripSessionCookie(r)
			next.ServeHTTP(w, r)
			return
		}

		entityID, name, userType := a.lookupEntityByEmail(email)
		adminUser, adminRole := a.resolveAdminByEmail(email) // configured administrators[] emails only

		// Bar superadmin over the cloud tunnel: an SSO caller is never
		// elevated to superadmin no matter what config says. A superadmin
		// email is honored only as a plain roster identity (if any); with no
		// roster entity it falls through to the rejection below.
		if adminRole == "superadmin" {
			log.Printf("outpost SSO: %s is superadmin — barred from cloud, not elevating", email)
			adminUser, adminRole = "", ""
		}

		// Reject only when the email is neither a roster entity nor an admin.
		if entityID == "" && adminRole == "" {
			log.Printf("outpost SSO: rejected %s — not in roster", email)
			renderSSOForbidden(w, r, email)
			return
		}

		// The display name comes from what classgo knows, never from the
		// unsigned Remote-Name: the roster name, else the verified email's
		// local part.
		displayName := name
		if displayName == "" {
			displayName = localPart(email)
		}
		// Admin role comes solely from classgo's administrators list; the
		// signed role is logged for visibility but never grants admin — see
		// the comment above.
		role := "user"
		if adminRole == "admin" {
			role = "admin"
		}
		// Prefer the roster entity for the session username; an admin known
		// only by email gets the admin's configured OS username.
		username := strings.ToLower(entityID)
		if username == "" {
			username = strings.ToLower(firstNonEmpty(adminUser, email))
		}
		id := auth.Identity{
			Username:     username,
			Role:         role,
			UserType:     userType,
			EntityID:     entityID,
			DisplayName:  displayName,
			SSOPrincipal: email,
		}

		token := a.addOrCreateSession(r, w, id)
		log.Printf("outpost SSO: %s (role=%s, type=%s, entity=%s, signed_role=%q)",
			id.Username, id.Role, id.UserType, id.EntityID, signedRole)
		// Inject the cookie into the inbound request so downstream
		// RequireAuth/RequireAdmin handlers see the session on this
		// same request — without this, the freshly-minted session only
		// kicks in on the next request and the first cloud-origin call
		// still redirects to /login.
		injectSessionCookie(r, token)

		next.ServeHTTP(w, r)
	})
}

// lookupEntityByEmail finds the (entityID, "FirstName LastName", userType)
// tuple for the given email across students, parents, teachers. Returns
// ("", "", "") on miss. Email is case-insensitive.
func (a *App) lookupEntityByEmail(email string) (entityID, name, userType string) {
	if strings.TrimSpace(email) == "" {
		return "", "", ""
	}
	for _, tbl := range []struct{ name, typ string }{
		{"students", "student"}, {"parents", "parent"}, {"teachers", "teacher"},
	} {
		var id, fn, ln string
		err := a.DB.QueryRow(
			fmt.Sprintf("SELECT id, first_name, last_name FROM %s WHERE LOWER(email) = LOWER(?) AND deleted = 0 LIMIT 1", tbl.name),
			email,
		).Scan(&id, &fn, &ln)
		if err == nil {
			return id, strings.TrimSpace(fn + " " + ln), tbl.typ
		}
		if err != sql.ErrNoRows {
			// Schema mismatch (e.g. missing `deleted` column on legacy
			// DBs). Surface once; the next table query may succeed.
			log.Printf("outpost SSO lookup %s: %v", tbl.name, err)
		}
	}
	return "", "", ""
}

// injectSessionCookie appends the session cookie to the request's
// Cookie header so a same-request downstream call to
// auth.GetSessionToken finds it. Idempotent: if the same cookie name
// is already present, the existing value is replaced rather than
// duplicated (browsers handle dup-cookies inconsistently, and the
// classgo handlers use the first one they find).
func injectSessionCookie(r *http.Request, token string) {
	stripSessionCookie(r)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: token})
}

// stripSessionCookie removes every classgo_session cookie from the request's
// Cookie headers (all of them, not just the first), keeping other cookies such
// as the logout marker. Downstream handlers then see no session at all.
func stripSessionCookie(r *http.Request) {
	var kept []string
	for _, line := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(line, ";") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			name, _, _ := strings.Cut(p, "=")
			if strings.TrimSpace(name) == auth.SessionCookie {
				continue
			}
			kept = append(kept, p)
		}
	}
	r.Header.Del("Cookie")
	if len(kept) > 0 {
		r.Header.Set("Cookie", strings.Join(kept, "; "))
	}
}

// renderSSOForbidden writes a friendly 403 page when an SSO-vouched
// email isn't present in classgo's local roster. Same idea as a local
// /api/login miss but with a human-readable explanation since the
// caller didn't type credentials themselves — they were brought here
// by cloudbox and need to know why the app refused them.
func renderSSOForbidden(w http.ResponseWriter, _ *http.Request, email string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	// Tiny inline template — keeping it dependency-free so an SSO
	// rejection page never relies on the same template / static
	// asset paths a healthy session would use.
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Access denied</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
body{font-family:-apple-system,BlinkMacSystemFont,Segoe UI,sans-serif;background:#0f172a;color:#e2e8f0;margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:1rem}
.card{max-width:32rem;background:#1e293b;border:1px solid #334155;border-radius:1rem;padding:2rem;text-align:center}
h1{margin:0 0 .75rem;font-size:1.5rem;color:#f8fafc}
p{margin:.5rem 0;line-height:1.5;color:#cbd5e1}
.email{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;background:#0f172a;padding:.125rem .5rem;border-radius:.25rem;color:#fbbf24}
</style></head><body><div class="card">
<h1>Access denied</h1>
<p>Cloudbox signed you in as <span class="email">%s</span>, but this email is not on the roster for this application.</p>
<p>Ask the operator to add your account, then try again.</p>
</div></body></html>`, htmlEscape(email))
}

// htmlEscape is a minimal escape for the four characters that matter
// in a text-content context. Kept inline so renderSSOForbidden has no
// import or template dependency.
func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	return r.Replace(s)
}

// firstNonEmpty returns the first non-empty string from the inputs.
func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// remoteUserMatches reports whether the request's Remote-User is acceptable
// for the signed email: absent, or exactly one non-empty value equal to the
// email in any letter case.
func remoteUserMatches(h http.Header, email string) bool {
	values, present := h[http.CanonicalHeaderKey(headerRemoteUser)]
	if !present {
		return true
	}
	if len(values) != 1 {
		return false
	}
	v := strings.TrimSpace(values[0])
	return v != "" && email != "" && strings.EqualFold(v, email)
}

// localPart returns the email's local-part (before @) or the input as-is
// when no @ is present. Used as the SSO display name when the verified email
// has no roster name.
func localPart(email string) string {
	if i := strings.IndexByte(email, '@'); i > 0 {
		return email[:i]
	}
	return email
}

// PrefixPath returns the cloud-routable absolute path for `rel` (e.g.
// "/home", "/admin"). When the request carries X-Forwarded-Prefix —
// i.e. it came through outpost+cloudbox at /h/<host>/app/<name>/... —
// the prefix is prepended so a browser navigating to the returned
// string lands inside the proxy mount. Direct LAN/loopback requests
// (no prefix) get the input back unchanged.
//
// Use this whenever an HTTP handler returns a redirect target in a
// JSON response body — outpost's reverse-proxy rewrite only fixes up
// the `Location` response header, not arbitrary JSON fields. The
// classic regression is a login API returning `{"redirect":"/home"}`
// and the browser navigating to https://<cloudbox>/home (which 404s
// at the cloudbox root) instead of https://<cloudbox>/h/<host>/app/
// <name>/home.
//
// http.Redirect callers don't need this — they set the Location
// header, which outpost's ModifyResponse rewrites already.
func PrefixPath(r *http.Request, rel string) string {
	prefix := strings.TrimSpace(r.Header.Get(headerForwardedPrefix))
	if prefix == "" || prefix == "/" {
		return rel
	}
	prefix = strings.TrimRight(prefix, "/")
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	return prefix + rel
}

// BasePrefix returns the public mount prefix templates should use as
// `<base href>` so relative asset and fetch URLs resolve correctly
// through outpost+cloudbox. The contract:
//
//   - When X-Forwarded-Prefix is set (request came through the matrix
//     tunnel), return that value with a trailing "/" — e.g.
//     "/h/classroom/app/lern-demo/". Browsers resolve relative URLs in
//     <base> contexts against this prefix, so `<img src="static/foo.png">`
//     fetches "/h/classroom/app/lern-demo/static/foo.png" through cloudbox
//     instead of leaking out to "/static/foo.png" (which on cloudbox is
//     a 404 / wrong host).
//
//   - When X-Forwarded-Prefix is absent (LAN/direct loopback), return
//     "/". Same templates render the same relative URLs; they resolve
//     against the local server root.
//
// Trailing "/" is required: HTML <base> uses the LAST "/" in href as
// the directory anchor. "/h/classroom/app/lern-demo" (no trailing slash)
// would resolve "static/foo" against "/h/classroom/app/" — escaping the
// mount.
func BasePrefix(r *http.Request) string {
	p := strings.TrimSpace(r.Header.Get(headerForwardedPrefix))
	if p == "" {
		return "/"
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p
}

// IsCloudRequest reports whether the request arrived through the
// outpost+cloudbox tunnel (vs. a direct LAN/loopback hit). Outpost stamps
// X-Forwarded-Prefix on every tunnel request and strips it on LAN-direct
// requests, so presence is the canonical cloud-origin signal. The check is
// fail-safe for access control: a LAN caller forging the header only makes
// itself look *more* like cloud, which can only restrict it further (see
// RequireLAN), never grant access.
func IsCloudRequest(r *http.Request) bool {
	return r.Header.Get(headerForwardedPrefix) != ""
}
