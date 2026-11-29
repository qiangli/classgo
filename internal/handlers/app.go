package handlers

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"classgo/internal/auth"
	"classgo/internal/database"
	"classgo/internal/datastore"
	"classgo/internal/fsperm"
	"classgo/internal/models"
	"classgo/internal/users"
)

type App struct {
	DB             *sql.DB
	Tmpl           *template.Template
	AppName        string
	DataDir        string
	PinMode        string // "off", "center", "per-student"
	Sessions       *auth.SessionStore
	RateLimiter    *RateLimiter
	LoginLimiter   *LoginLimiter
	Administrators []models.Administrator // from config.json
	ProcessUser    string                 // OS user who started this process (always superadmin)
	principalOS    string                 // overrides runtime.GOOS for the admin name rules (tests)
	principalHost  string                 // overrides the Windows computer name for the admin lockout key (tests)
	Outpost        models.OutpostConfig   // SSO + bottom-up provisioning when classgo runs behind outpost
	ConfigPath     string                 // absolute path of the config.json that was loaded; saveConfig writes back here

	dailyPIN   string
	pinDate    string
	requirePIN bool
	mu         sync.Mutex

	progressMu    sync.RWMutex
	progressCache map[string]models.ProgressStats // key: studentID
	progressStart string                          // cached date range start
	progressEnd   string                          // cached date range end

	uploadMu    sync.Mutex
	uploadCache map[string]*UploadEntry // keyed by upload ID

	// outpostClient is an optional override for the HTTP client used to
	// reach outpost's provisioning relay. Tests inject one wired to a
	// httptest server. Production leaves this nil and the relay path
	// builds a short-timeout default on demand.
	outpostClient *http.Client
}

// UploadEntry holds parsed import data between the preview and execute steps.
type UploadEntry struct {
	Format    string                 // "namelist" or "data"
	Entries   []models.NamelistEntry // for namelist format
	Data      *datastore.EntityData  // for data format
	ExpiresAt time.Time
}

func (a *App) storeUpload(id string, entry *UploadEntry) {
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	if a.uploadCache == nil {
		a.uploadCache = make(map[string]*UploadEntry)
	}
	// Lazy cleanup of expired entries
	now := time.Now()
	for k, v := range a.uploadCache {
		if now.After(v.ExpiresAt) {
			delete(a.uploadCache, k)
		}
	}
	a.uploadCache[id] = entry
}

func (a *App) getUpload(id string) *UploadEntry {
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	entry, ok := a.uploadCache[id]
	if !ok || time.Now().After(entry.ExpiresAt) {
		delete(a.uploadCache, id)
		return nil
	}
	return entry
}

func (a *App) deleteUpload(id string) {
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	delete(a.uploadCache, id)
}

// InvalidateProgressCache removes a single student's cached progress stats.
func (a *App) InvalidateProgressCache(studentID string) {
	a.progressMu.Lock()
	delete(a.progressCache, studentID)
	a.progressMu.Unlock()
}

// ClearProgressCache resets the entire progress cache.
func (a *App) ClearProgressCache() {
	a.progressMu.Lock()
	a.progressCache = nil
	a.progressMu.Unlock()
}

// RequireAuth wraps a handler to require authentication (any role). Redirects to login.
func (a *App) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.GetSessionToken(r)
		if token == "" {
			http.Redirect(w, r, auth.LoginPath, http.StatusFound)
			return
		}
		if _, ok := a.Sessions.Get(token); !ok {
			auth.ClearSessionCookie(w)
			http.Redirect(w, r, auth.LoginPath, http.StatusFound)
			return
		}
		next(w, r)
	}
}

// RequireAdmin wraps a handler to require admin role. Redirects to admin login.
func (a *App) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.GetSessionToken(r)
		if token == "" {
			http.Redirect(w, r, auth.AdminLoginPath, http.StatusFound)
			return
		}
		sess, ok := a.Sessions.Get(token)
		if !ok || sess.Role != "admin" {
			http.Redirect(w, r, auth.AdminLoginPath, http.StatusFound)
			return
		}
		next(w, r)
	}
}

// RequireAdminAPI wraps an API handler to require admin role, returning 401/403 JSON.
func (a *App) RequireAdminAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.GetSessionToken(r)
		if token == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Authentication required"})
			return
		}
		sess, ok := a.Sessions.Get(token)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Session expired"})
			return
		}
		if sess.Role != "admin" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Admin access required"})
			return
		}
		next(w, r)
	}
}

// RequireSuperAdminAPI wraps an API handler to require superadmin role.
// Superadmin routes are LAN-only: a cloud-tunnel request gets the same 404
// RequireLAN gives, whatever its session, so a superadmin session made on the
// local network cannot be used through the tunnel either.
func (a *App) RequireSuperAdminAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.SuperAdminSession(w, r) == nil {
			return
		}
		next(w, r)
	}
}

// SuperAdminSession is the one superadmin check, for RequireSuperAdminAPI and
// for a handler that allows a superadmin-only action on a route open to other
// callers (the delete action of /api/v1/data). It returns the caller's session
// when the request comes from the local network and the active identity is a
// superadmin admin. Otherwise it writes the answer and returns nil: 404 for
// every cloud-tunnel request, whatever its session (superadmin is LAN-only);
// 401 without a valid session; 403 for any other identity.
func (a *App) SuperAdminSession(w http.ResponseWriter, r *http.Request) *auth.Session {
	if IsCloudRequest(r) {
		http.NotFound(w, r)
		return nil
	}
	token := auth.GetSessionToken(r)
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Authentication required"})
		return nil
	}
	sess, ok := a.Sessions.Get(token)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Session expired"})
		return nil
	}
	if sess.Role != "admin" || !sess.IsSuperAdmin {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Superadmin access required"})
		return nil
	}
	return &sess
}

// RequireLAN restricts a route to the local network, rejecting cloud-tunnel
// requests with 404. It backs the physical-presence surfaces (kiosk, front-desk
// check-in, PIN) that make no sense — and must not be reachable — over the
// cloud. classgo is the authoritative enforcer: outpost's per-app
// lan_only_paths list is no longer required (any future custom app follows this
// same pattern instead of maintaining a path list in the proxy config). The
// 404 mirrors outpost's historical behavior so the cloud caller can't even
// distinguish a blocked route from a missing one.
func (a *App) RequireLAN(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if IsCloudRequest(r) {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	}
}

// getAdminRole returns the admin role for the given OS username.
// The process owner is always "superadmin". Other users are looked up
// in the Administrators config list. Returns "" if the user is not authorized.
func (a *App) getAdminRole(username string) string {
	_, role := a.findAdminRecord(username)
	return role
}

// findAdminRecord returns the configured account a typed login name names —
// the process owner first, then the administrators entries in order — and
// its role, or ("", "") when it names none. Names are compared with
// matchAdminName under this host's rules.
func (a *App) findAdminRecord(typed string) (record, role string) {
	windows := a.windowsNames()
	if matchAdminName(typed, a.ProcessUser, windows) {
		return a.ProcessUser, "superadmin"
	}
	for _, admin := range a.Administrators {
		if matchAdminName(typed, admin.Username, windows) {
			return admin.Username, normalizeAdminRole(admin.Role)
		}
	}
	return "", ""
}

// windowsNames reports whether admin account names follow the Windows
// principal rules (matchAdminName). principalOS overrides the host OS in
// tests.
func (a *App) windowsNames() bool {
	goos := a.principalOS
	if goos == "" {
		goos = runtime.GOOS
	}
	return goos == "windows"
}

// matchAdminName reports whether the typed login name names the configured
// account record. On Windows a name is a principal, DOMAIN\user (or a UPN):
// a qualified typed name matches only the same qualified record (letter case
// aside), and the bare shorthand "user" matches a record whose account part
// is "user", so it resolves to that record's principal, which is what the OS
// then authenticates. "OTHER\user" never matches "OFFICE\user". Elsewhere
// (macOS, Linux) names carry no domain and sameUser's case-insensitive
// compare applies, unchanged.
func matchAdminName(typed, record string, windows bool) bool {
	if !windows {
		return sameUser(typed, record)
	}
	t := strings.ToLower(strings.TrimSpace(typed))
	r := strings.ToLower(strings.TrimSpace(record))
	if t == "" || r == "" {
		return false
	}
	if strings.ContainsAny(t, `\@`) {
		return t == r
	}
	return bareUser(r) == t
}

// normalizeAdminRole canonicalizes a configured role, defaulting an
// empty/unknown value to "admin".
func normalizeAdminRole(role string) string {
	if role == "superadmin" || role == "admin" {
		return role
	}
	return "admin"
}

// resolveAdmin maps a login identifier — either an OS username or an admin's
// configured email alias — to the canonical OS username and admin role. Returns
// ("", "") when the identifier is not an administrator. Email matching is
// case-insensitive; username matching reuses sameUser (Windows-aware). The
// returned username is what the OS authenticator (auth.Authenticate) and
// session identity should use, so callers get the same login flow whether the
// user typed their username or their email.
func (a *App) resolveAdmin(idOrEmail string) (username, role string) {
	username, role, _ = a.resolveAdminAccount(idOrEmail)
	return username, role
}

// resolveAdminAccount is resolveAdmin plus the account's stable lockout key.
// The key comes from the matched record — the process owner, or the
// administrators entry matched by email alias or by username — never from the
// typed form, so every way of naming one account ("John", "COMPUTER\John",
// "JOHN", its email alias) spends one LoginLimiter budget. It is "admin:" and
// the record's lower-cased canonical name: on Windows the full principal
// (DOMAIN\user), so two principals with the same account part never share
// one; elsewhere the bare account name. An entry for the process owner
// shares the owner's key. On Windows the returned username, the OS
// authentication input, is the matched record's principal, so the account
// authorized is the account authenticated; elsewhere it is the typed name.
func (a *App) resolveAdminAccount(idOrEmail string) (username, role, limiterKey string) {
	id := strings.TrimSpace(idOrEmail)
	record := ""
	if strings.Contains(id, "@") {
		for _, admin := range a.Administrators {
			if admin.Email != "" && strings.EqualFold(admin.Email, id) {
				username, role, record = admin.Username, normalizeAdminRole(admin.Role), admin.Username
				break
			}
		}
	}
	if record == "" {
		record, role = a.findAdminRecord(id)
		if role == "" {
			return "", "", ""
		}
		username = id
		if a.windowsNames() {
			username = record
		}
	}
	if a.windowsNames() {
		// On Windows the account is the full principal, DOMAIN\user: its
		// bare, qualified and email forms all resolved to this record, and
		// two principals with the same account part are two accounts. The
		// key is the canonical principal, so equivalent forms of one local
		// account in different records share one budget.
		return username, role, "admin:" + a.windowsPrincipalKey(record)
	}
	if sameUser(record, a.ProcessUser) {
		record = a.ProcessUser
	}
	return username, role, "admin:" + bareUser(record)
}

// windowsPrincipalKey canonicalizes a Windows principal for the lockout key,
// lower-cased. The OS authenticates a bare "user", ".\user" and
// "COMPUTER\user" (this machine's name) as the same local account
// (auth.Authenticate gives a bare name the "." local domain), so all three
// map to ".\user". Any other domain keeps its "DOMAIN\user" form, and a UPN
// ("user@domain") is kept whole.
func (a *App) windowsPrincipalKey(record string) string {
	r := strings.ToLower(strings.TrimSpace(record))
	i := strings.LastIndex(r, `\`)
	if i < 0 {
		if strings.Contains(r, "@") {
			return r
		}
		return `.\` + r
	}
	domain, user := r[:i], r[i+1:]
	if domain == "" || domain == "." || domain == a.windowsComputerName() {
		return `.\` + user
	}
	return domain + `\` + user
}

// windowsComputerName is this machine's name, lower-cased: principalHost in
// tests, else COMPUTERNAME, else the first label of the host name.
func (a *App) windowsComputerName() string {
	name := a.principalHost
	if name == "" {
		name = os.Getenv("COMPUTERNAME")
	}
	if name == "" {
		if h, err := os.Hostname(); err == nil {
			name, _, _ = strings.Cut(h, ".")
		}
	}
	return strings.ToLower(strings.TrimSpace(name))
}

// resolveAdminByEmail maps a verified SSO email to the administrators entry
// whose configured email alias equals it (case-insensitive), returning that
// entry's OS username and role, or ("", "") when no entry has that email.
// It never matches by username: an SSO identity is an email, and an email
// whose local part happens to equal an administrator's username is not that
// administrator.
func (a *App) resolveAdminByEmail(email string) (username, role string) {
	email = strings.TrimSpace(email)
	if email == "" {
		return "", ""
	}
	for _, admin := range a.Administrators {
		if admin.Email != "" && strings.EqualFold(strings.TrimSpace(admin.Email), email) {
			return admin.Username, normalizeAdminRole(admin.Role)
		}
	}
	return "", ""
}

// sameUser reports whether two OS usernames identify the same account. It
// tolerates Windows quirks: case-insensitivity and an optional "DOMAIN\" or
// "@domain" qualifier, so a user enrolled as "COMPUTER\John" (the form os/user
// reports, and what lands in config.json) can also log in as bare "John". On
// Unix the names carry neither separator, so this reduces to a case-insensitive
// compare.
func sameUser(a, b string) bool {
	if a == b {
		return true
	}
	return bareUser(a) == bareUser(b)
}

// bareUser strips any "DOMAIN\" prefix or "@domain" suffix and lowercases the
// remaining account name.
func bareUser(name string) string {
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	if before, _, found := strings.Cut(name, "@"); found {
		name = before
	}
	return strings.ToLower(name)
}

// HandleLogin redirects to the unified entry page with mode=login.
func (a *App) HandleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		token := auth.GetSessionToken(r)
		if token != "" {
			if sess, ok := a.Sessions.Get(token); ok {
				// Redirect based on active identity role.
				if sess.Role == "admin" {
					http.Redirect(w, r, "/admin", http.StatusFound)
				} else if sess.Role == "guest" {
					http.Redirect(w, r, "/kiosk", http.StatusFound)
				} else {
					http.Redirect(w, r, "/home", http.StatusFound)
				}
				return
			}
		}
		http.Redirect(w, r, "/?mode=login", http.StatusFound)
		return
	}

	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
}

// HandleAdminLogin serves the dedicated admin login page.
func (a *App) HandleAdminLogin(w http.ResponseWriter, r *http.Request) {
	// If already authenticated as admin, redirect to admin dashboard
	token := auth.GetSessionToken(r)
	if token != "" {
		if sess, ok := a.Sessions.Get(token); ok && sess.Role == "admin" {
			http.Redirect(w, r, "/admin", http.StatusFound)
			return
		}
	}
	a.Tmpl.ExecuteTemplate(w, "admin_login.html", models.CheckInPageData{
		AppName:    a.AppName,
		BasePrefix: BasePrefix(r),
	})
}

// HandleLoginAPI handles login POST as JSON API.
// HandleAdminLoginAPI handles admin login POST as JSON API.
func (a *App) HandleAdminLoginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	if req.Username == "" || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Username and password required"})
		return
	}

	// Resolve the identifier (OS username OR an admin's email alias) to the
	// canonical OS username + role, then run the unchanged OS-password login.
	osUser, adminRole, limiterKey := a.resolveAdminAccount(req.Username)
	if adminRole == "" {
		log.Printf("Admin login blocked for %q: not in administrators list", req.Username)
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Access denied. User not authorized as administrator."})
		return
	}
	// Rate-limit before touching the OS authenticator: auth.Authenticate calls
	// LogonUserW/dscl/PAM, and repeated failures there can trip the OS account's
	// lockout policy — denying every login (incl. SSH) until it resets. Key on
	// the matched account's stable key (resolveAdminAccount) so every form of
	// its username and its email alias share one budget, with the switcher's
	// admin add too.
	clientIP := ClientIP(r)
	att, locked := a.beginLogin(w, limiterKey, clientIP)
	if locked {
		return
	}
	defer att.End()
	if err := auth.Authenticate(osUser, req.Password); err != nil {
		att.Fail()
		log.Printf("Admin login failed for %q: %v", osUser, err)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid credentials"})
		return
	}
	att.Succeed()

	id := auth.Identity{
		Username:     osUser,
		Role:         "admin",
		DisplayName:  osUser,
		IsSuperAdmin: adminRole == "superadmin",
	}
	token := a.addOrCreateSession(r, w, id)
	if adminRole == "superadmin" {
		a.Sessions.SetSuperAdmin(token)
	}
	log.Printf("Admin login: %s (role: %s)", req.Username, adminRole)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role": "admin", "redirect": PrefixPath(r, "/admin")})
}

func (a *App) HandleLoginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Email     string `json:"email"` // email address — the user-facing login credential
		Password  string `json:"password"`
		Action    string `json:"action"`     // "login", "setup", "signup", "check"
		FirstName string `json:"first_name"` // for signup
		LastName  string `json:"last_name"`  // for signup
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	clientIP := ClientIP(r)

	switch req.Action {
	case "check":
		// Check if the email maps to an entity AND already has a password
		// set (for first-time detection). Always returns ok=true with
		// has_password=false on no-match so the UI doesn't leak which
		// emails are registered.
		if req.Email == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Email required"})
			return
		}
		entityID, _, ambiguous := a.resolveLoginEntityByEmail(req.Email)
		if ambiguous {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "This email is associated with more than one account. Please contact your administrator."})
			return
		}
		if entityID == "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "has_password": false})
			return
		}
		username := strings.ToLower(entityID)
		user, _ := users.Get(a.DB, username)
		hasPassword := user != nil && user.PasswordHash != ""
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "has_password": hasPassword})

	case "setup":
		// First-time password setup
		if req.Email == "" || req.Password == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Email and password required"})
			return
		}
		if len(req.Password) < 4 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Password must be at least 4 characters"})
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		// The same lockout key as the login path (userLimiterKey), checked
		// before any differing answer, so a setup-endpoint probe can't
		// bypass the limiter that the login endpoint enforces.
		entityID, name, ambiguous := a.resolveLoginEntityByEmail(email)
		limiterKey := userLimiterKey(entityID, email)
		att, locked := a.beginLogin(w, limiterKey, clientIP)
		if locked {
			return
		}
		defer att.End()
		// Both "unknown email" and "ambiguous email" return the same
		// generic rejection. Distinct messages would let an attacker
		// probe the setup endpoint to enumerate which emails are on
		// file (or are on file twice). Count each as a failure against
		// the per-(email, IP) limiter so repeated probing trips the
		// same lockout the login endpoint uses.
		if ambiguous || entityID == "" {
			att.Fail()
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "Account setup is not available for this email. Please contact your administrator."})
			return
		}
		username := strings.ToLower(entityID)
		// Setup only gives a first password: it never authenticates an
		// account that already has one. That account signs in through
		// the login action, and a setup for it is refused like a wrong
		// password, counted, with the tally left as it is.
		created, err := users.SetInitialPassword(a.DB, username, name, email, req.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to create account"})
			return
		}
		if !created {
			att.Fail()
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid credentials"})
			return
		}
		userType := a.detectUserType(entityID)
		id := auth.Identity{
			Username:    username,
			Role:        "user",
			UserType:    userType,
			EntityID:    entityID,
			DisplayName: name,
		}
		a.addOrCreateSession(r, w, id)
		// Bottom-up provisioning: now that this entity has a working
		// account, push the grant to cloudbox so the user sees the
		// classgo tile on their cloudbox dashboard. No-op when outpost
		// isn't wired.
		a.ProvisionUser(email, name, "user")
		att.Succeed()
		log.Printf("User setup + login: %s (%s, %s)", name, username, userType)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role": "user", "redirect": PrefixPath(r, "/profile")})

	case "login", "":
		// Regular user login via Memos credentials, keyed off email →
		// EntityID resolution. The Memos username is still the
		// lowercased EntityID so existing PasswordHash rows keep
		// working across the credential-shape change.
		if req.Email == "" || req.Password == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Email and password required"})
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		// Per-account + per-IP lockout, keyed like the switcher's user
		// add (userLimiterKey) so the two share one budget per account.
		// Checked BEFORE any credential check or differing answer, so a
		// locked-out caller learns nothing about the email.
		entityID, displayName, ambiguous := a.resolveLoginEntityByEmail(email)
		limiterKey := userLimiterKey(entityID, email)
		att, locked := a.beginLogin(w, limiterKey, clientIP)
		if locked {
			return
		}
		defer att.End()
		if ambiguous {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "This email is associated with more than one account. Please contact your administrator."})
			return
		}
		if entityID == "" {
			att.Fail()
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid credentials"})
			return
		}
		username := strings.ToLower(entityID)
		user, err := users.Get(a.DB, username)
		if err != nil || user == nil {
			att.Fail()
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid credentials"})
			return
		}
		if err := users.VerifyPassword(user, req.Password); err != nil {
			att.Fail()
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid credentials"})
			return
		}
		att.Succeed()
		userType := a.detectUserType(entityID)
		if user.Nickname != "" {
			displayName = user.Nickname
		}
		id := auth.Identity{
			Username:    username,
			Role:        "user",
			UserType:    userType,
			EntityID:    entityID,
			DisplayName: displayName,
		}
		a.addOrCreateSession(r, w, id)
		log.Printf("User login: %s (%s, %s)", displayName, username, userType)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role": "user", "redirect": PrefixPath(r, "/home")})

	case "signup":
		// Signup by name + email: find or create student, then create
		// login account. Email is required because login is keyed on
		// it — a signed-up user with no email could never log in.
		if req.FirstName == "" || req.LastName == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "First name and last name are required"})
			return
		}
		if req.Email == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Email is required"})
			return
		}
		if len(req.Password) < 4 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Password must be at least 4 characters"})
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		// Signup gives a first password, so it goes through the same
		// account/address lockout reservation as setup and login, before
		// anything changes the roster or issues a session. The account is
		// the entity the name names, else the one the email names; a new
		// person is keyed on the email (userLimiterKey's unresolved key).
		//
		// The binding is read again once the reservation is held: a signup
		// queued behind another may find the email or name bound meanwhile,
		// and then takes the reservation of the account they now name.
		var existingID, existingByName string
		var ambiguous bool
		var att *LoginAttempt
		for tries := 0; ; tries++ {
			existingID, _, ambiguous = a.resolveLoginEntityByEmail(email)
			existingByName = a.findEntityByName(req.FirstName, req.LastName)
			key := userLimiterKey(firstNonEmpty(existingByName, existingID), email)
			next, locked := a.beginLogin(w, key, clientIP)
			if locked {
				return
			}
			existingID, _, ambiguous = a.resolveLoginEntityByEmail(email)
			existingByName = a.findEntityByName(req.FirstName, req.LastName)
			if userLimiterKey(firstNonEmpty(existingByName, existingID), email) == key {
				att = next
				break
			}
			next.End()
			if tries >= 3 {
				writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "Signup is busy for this account. Please try again."})
				return
			}
		}
		defer att.End()
		// An email already on the roster belongs to that entity only: a
		// signup under another name (or under no roster name) never binds it
		// a second time.
		if ambiguous || (existingID != "" && existingByName != existingID) {
			att.Fail()
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "This email is already associated with a different account."})
			return
		}
		// Find existing student by name, or create a new one with the
		// supplied email. Both claim the email atomically: the write
		// happens only while no live roster entity has that email.
		entityID := existingByName
		if entityID == "" {
			var taken bool
			entityID, taken = a.createStudent(req.FirstName, req.LastName, email)
			if taken {
				att.Fail()
				writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "This email is already associated with a different account."})
				return
			}
			if entityID == "" {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to create student record"})
				return
			}
		} else {
			// Existing entity: backfill the email row if empty, reject
			// if it conflicts with what's already on record.
			_, existingEmail := a.lookupEntity(entityID)
			existingEmail = strings.ToLower(strings.TrimSpace(existingEmail))
			if existingEmail == "" {
				if !a.setEntityEmail(entityID, email) {
					att.Fail()
					writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "This email is already associated with a different account."})
					return
				}
			} else if existingEmail != email {
				att.Fail()
				writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "An account for this name is already registered under a different email. Please contact your administrator."})
				return
			}
		}
		// Check if already has an account — means they should log in (or reset password via admin)
		username := strings.ToLower(entityID)
		existingUser, _ := users.Get(a.DB, username)
		if existingUser != nil && existingUser.PasswordHash != "" {
			att.Fail()
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "Account already exists. If you forgot your password, please check with your administrator."})
			return
		}
		// Create account
		name := req.FirstName + " " + req.LastName
		if n, _ := a.lookupEntity(entityID); n != "" {
			name = n
		}
		created, err := users.SetInitialPassword(a.DB, username, name, email, req.Password)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to create account"})
			return
		}
		if !created {
			att.Fail()
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "Account already exists. If you forgot your password, please check with your administrator."})
			return
		}
		userType := a.detectUserType(entityID)
		id := auth.Identity{
			Username:    username,
			Role:        "user",
			UserType:    userType,
			EntityID:    entityID,
			DisplayName: name,
		}
		a.addOrCreateSession(r, w, id)
		a.ProvisionUser(email, name, "user")
		att.Succeed()
		log.Printf("User signup: %s (%s, %s)", name, username, userType)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role": "user", "redirect": PrefixPath(r, "/profile")})

	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown action"})
	}
}

// HandleUserSearch searches across students, parents, teachers by id/name/email/phone.
func (a *App) HandleUserSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" || len(q) < 2 {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	like := "%" + q + "%"

	type searchResult struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Email     string `json:"email"`
		Phone     string `json:"phone"`
	}
	var results []searchResult

	for _, tbl := range []struct{ name, typ string }{{"students", "Student"}, {"parents", "Parent"}, {"teachers", "Teacher"}} {
		rows, err := a.DB.Query(
			fmt.Sprintf(`SELECT id, first_name, last_name, COALESCE(email,''), COALESCE(phone,'') FROM %s
			 WHERE deleted = 0 AND (
			   LOWER(id) LIKE LOWER(?) OR
			   LOWER(first_name) LIKE LOWER(?) OR
			   LOWER(last_name) LIKE LOWER(?) OR
			   LOWER(first_name || ' ' || last_name) LIKE LOWER(?) OR
			   LOWER(COALESCE(email,'')) LIKE LOWER(?) OR
			   LOWER(COALESCE(phone,'')) LIKE LOWER(?)
			 ) LIMIT 5`, tbl.name),
			like, like, like, like, like, like,
		)
		if err != nil {
			continue
		}
		for rows.Next() {
			var r searchResult
			r.Type = tbl.typ
			rows.Scan(&r.ID, &r.FirstName, &r.LastName, &r.Email, &r.Phone)
			results = append(results, r)
		}
		rows.Close()
	}

	if results == nil {
		results = []searchResult{}
	}
	writeJSON(w, http.StatusOK, results)
}

// lookupEntity returns "FirstName LastName" and email for any entity ID across students/parents/teachers.
func (a *App) lookupEntity(entityID string) (name, email string) {
	for _, tbl := range []string{"students", "parents", "teachers"} {
		var fn, ln, em string
		err := a.DB.QueryRow(
			fmt.Sprintf("SELECT first_name, last_name, COALESCE(email,'') FROM %s WHERE id = ?", tbl),
			entityID,
		).Scan(&fn, &ln, &em)
		if err == nil {
			return fn + " " + ln, em
		}
	}
	return "", ""
}

// resolveLoginEntityByEmail finds the single entity (student / parent /
// teacher) whose email matches (case-insensitive). Returns ("", "", true)
// when the email matches more than one entity — the login caller must
// reject with an "ambiguous" error rather than silently picking one,
// since the email is the credential and choosing arbitrarily would let
// the wrong person in. Returns ("", "", false) when no match exists.
//
// Distinct from the SSO-side lookupEntityByEmail in outpost_sso.go, which
// picks the first match silently — for SSO the email is already vouched
// for upstream, so ambiguity is a directory-data problem, not a
// credential problem.
func (a *App) resolveLoginEntityByEmail(email string) (entityID, name string, ambiguous bool) {
	em := strings.ToLower(strings.TrimSpace(email))
	if em == "" {
		return "", "", false
	}
	var matches []struct{ id, name string }
	for _, tbl := range []string{"students", "parents", "teachers"} {
		rows, err := a.DB.Query(
			fmt.Sprintf("SELECT id, first_name, last_name FROM %s WHERE deleted = 0 AND LOWER(COALESCE(email,'')) = ?", tbl),
			em,
		)
		if err != nil {
			continue
		}
		for rows.Next() {
			var id, fn, ln string
			if rows.Scan(&id, &fn, &ln) == nil {
				matches = append(matches, struct{ id, name string }{id, fn + " " + ln})
			}
		}
		rows.Close()
	}
	if len(matches) == 0 {
		return "", "", false
	}
	if len(matches) > 1 {
		return "", "", true
	}
	return matches[0].id, matches[0].name, false
}

// emailFreeClause is the SQL condition, with one email parameter, that no
// live student, parent or teacher has that email (in any letter case).
const emailFreeClause = `NOT EXISTS (SELECT 1 FROM students WHERE deleted = 0 AND LOWER(COALESCE(email,'')) = LOWER(?1))
	AND NOT EXISTS (SELECT 1 FROM parents WHERE deleted = 0 AND LOWER(COALESCE(email,'')) = LOWER(?1))
	AND NOT EXISTS (SELECT 1 FROM teachers WHERE deleted = 0 AND LOWER(COALESCE(email,'')) = LOWER(?1))`

// createStudent inserts a new student with an auto-generated ID and the given
// email, and returns the ID. The insert claims the email atomically: it
// happens only while no live roster entity has that email; otherwise nothing
// is written and taken is true. It returns ("", false) on a database error.
func (a *App) createStudent(firstName, lastName, email string) (id string, taken bool) {
	// Generate next student ID: find max numeric suffix and increment
	var maxID string
	a.DB.QueryRow("SELECT id FROM students WHERE id LIKE 'S%' ORDER BY CAST(SUBSTR(id, 2) AS INTEGER) DESC LIMIT 1").Scan(&maxID)
	nextNum := 1
	if maxID != "" {
		fmt.Sscanf(maxID[1:], "%d", &nextNum)
		nextNum++
	}
	newID := fmt.Sprintf("S%03d", nextNum)
	res, err := a.DB.Exec(
		"INSERT INTO students (id, first_name, last_name, email, active) SELECT ?2, ?3, ?4, ?1, 1 WHERE "+emailFreeClause,
		email, newID, firstName, lastName,
	)
	if err != nil {
		log.Printf("createStudent error: %v", err)
		return "", false
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", true
	}
	log.Printf("Created new student: %s %s (%s)", firstName, lastName, newID)
	return newID, false
}

// setEntityEmail backfills the email column for an existing entity that has
// none, during signup. The update claims the email atomically: it happens
// only while no live roster entity has that email. It reports whether the
// email was set.
func (a *App) setEntityEmail(entityID, email string) bool {
	for _, tbl := range []string{"students", "parents", "teachers"} {
		res, err := a.DB.Exec(
			fmt.Sprintf("UPDATE %s SET email = ?1 WHERE id = ?2 AND COALESCE(email,'') = '' AND ", tbl)+emailFreeClause,
			email, entityID,
		)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				return true
			}
		}
	}
	return false
}

// findEntityByName searches students, parents, teachers by first+last name and returns the entity ID.
func (a *App) findEntityByName(firstName, lastName string) string {
	for _, tbl := range []string{"students", "parents", "teachers"} {
		var id string
		err := a.DB.QueryRow(
			fmt.Sprintf("SELECT id FROM %s WHERE LOWER(first_name) = LOWER(?) AND LOWER(last_name) = LOWER(?) AND deleted = 0", tbl),
			firstName, lastName,
		).Scan(&id)
		if err == nil {
			return id
		}
	}
	return ""
}

// detectUserType determines whether an entity ID belongs to a student, parent, or teacher.
func (a *App) detectUserType(entityID string) string {
	for _, tbl := range []struct{ name, typ string }{{"students", "student"}, {"parents", "parent"}, {"teachers", "teacher"}} {
		var id string
		err := a.DB.QueryRow(fmt.Sprintf("SELECT id FROM %s WHERE id = ?", tbl.name), entityID).Scan(&id)
		if err == nil {
			return tbl.typ
		}
	}
	return ""
}

// userLimiterKey is the LoginLimiter key of a user credential check, shared
// by /api/login (login and first-time setup) and the switcher's user add so
// they spend one budget per account: "user:" and the lower-cased entity id for
// a known account, whichever form the caller typed. A caller whose email or id
// resolves to no single account gets a separate fallback key,
// "unresolved:" and the lower-cased email or id.
func userLimiterKey(entityID, typed string) string {
	if id := strings.ToLower(strings.TrimSpace(entityID)); id != "" {
		return "user:" + id
	}
	return "unresolved:" + strings.ToLower(strings.TrimSpace(typed))
}

// canonicalAccountID maps an entity id typed in any case to the known
// account's id: the local credential row (users are keyed on the lower-cased
// entity id) or a student, parent or teacher with that id. It returns "" when
// no account has that id.
func (a *App) canonicalAccountID(typed string) string {
	id := strings.TrimSpace(typed)
	if id == "" {
		return ""
	}
	if u, err := users.Get(a.DB, strings.ToLower(id)); err == nil && u != nil {
		return u.Username
	}
	for _, tbl := range []string{"students", "parents", "teachers"} {
		var found string
		if a.DB.QueryRow(fmt.Sprintf("SELECT id FROM %s WHERE LOWER(id) = LOWER(?)", tbl), id).Scan(&found) == nil {
			return found
		}
	}
	return ""
}

// GetAccountInfo returns account switcher data for templates, or nil if not authenticated.
func (a *App) GetAccountInfo(r *http.Request) *models.AccountInfo {
	token := auth.GetSessionToken(r)
	if token == "" {
		return nil
	}
	sess, ok := a.Sessions.Get(token)
	if !ok {
		return nil
	}
	info := &models.AccountInfo{
		ActiveIndex: sess.ActiveIndex,
		Identities:  make([]models.AccountIdentity, len(sess.Identities)),
	}
	for i, id := range sess.Identities {
		info.Identities[i] = models.AccountIdentity{
			Username:     id.Username,
			Role:         id.Role,
			UserType:     id.UserType,
			EntityID:     id.EntityID,
			IsSuperAdmin: id.IsSuperAdmin,
			DisplayName:  id.DisplayName,
		}
	}
	return info
}

// GetSession extracts the session from the request, returning nil if not authenticated.
func (a *App) GetSession(r *http.Request) *auth.Session {
	token := auth.GetSessionToken(r)
	if token == "" {
		return nil
	}
	sess, ok := a.Sessions.Get(token)
	if !ok {
		return nil
	}
	return &sess
}

// addOrCreateSession adds an identity to an existing session, or creates a new
// session if none exists. Sets the session cookie and switches to the new identity.
// Returns the session token.
func (a *App) addOrCreateSession(r *http.Request, w http.ResponseWriter, id auth.Identity) string {
	token := auth.GetSessionToken(r)
	if token != "" {
		if _, ok := a.Sessions.Get(token); ok {
			idx, err := a.Sessions.AddIdentity(token, id)
			if err == nil {
				a.Sessions.SwitchIdentity(token, idx)
				return token
			}
		}
	}
	// No existing session — create a new one.
	token = a.Sessions.CreateIdentity(id)
	auth.SetSessionCookie(w, token)
	return token
}

// HandleLogout clears the entire session (all identities) and redirects to login.
func (a *App) HandleLogout(w http.ResponseWriter, r *http.Request) {
	token := auth.GetSessionToken(r)
	if token != "" {
		a.Sessions.Delete(token)
	}
	auth.ClearSessionCookie(w)
	// On a cloud-tunnel request, clearing the session isn't enough: the
	// OutpostSSO middleware would re-mint a session from the trusted headers
	// on the very next request (the redirect below) and undo the logout. Drop
	// a short-lived marker so the middleware skips auto-mint until the
	// redirect chain lands on the login form. No-op for LAN callers.
	if IsCloudRequest(r) {
		auth.SetLogoutCookie(w)
	}
	http.Redirect(w, r, auth.LoginPath, http.StatusFound)
}

func (a *App) EnsureDailyPIN() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	today := time.Now().Format("2006-01-02")
	if a.pinDate != today {
		a.pinDate = today
		a.dailyPIN = fmt.Sprintf("%04d", rand.Intn(10000))
		log.Printf("New daily PIN for %s: %s", today, a.dailyPIN)
	}
	return a.dailyPIN
}

// SetPIN sets a known PIN for testing.
func (a *App) SetPIN(pin string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dailyPIN = pin
	a.pinDate = time.Now().Format("2006-01-02")
}

func (a *App) RequirePIN() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.requirePIN
}

func (a *App) SetRequirePIN(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.requirePIN = v
}

// HandlePINToggle toggles PIN requirement on/off via POST.
func (a *App) HandlePINToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RequirePIN bool `json:"require_pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	a.SetRequirePIN(req.RequirePIN)
	// Sync PinMode with toggle state
	if req.RequirePIN {
		a.PinMode = "center"
	} else {
		a.PinMode = "off"
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "require_pin": req.RequirePIN})
}

// HandleSettings returns current settings (PIN requirement, etc).
func (a *App) HandleSettings(w http.ResponseWriter, r *http.Request) {
	pinMode := a.PinMode
	if pinMode == "" {
		pinMode = "off"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"require_pin": a.RequirePIN(),
		"pin_mode":    pinMode,
	})
}

// ClientIP returns the client address the request came from. The
// X-Forwarded-For and X-Real-IP headers are trusted only on a request whose
// Outpost signature OutpostSSO has verified (outpostVerified): Outpost, the
// only proxy in front of ClassGo, overwrites X-Forwarded-For on what it
// signs. Every other request — LAN-direct, unsigned or badly signed, from a
// loopback peer or not — uses the socket peer (RemoteAddr), so a caller
// cannot choose the address the lockouts, the check-in rate limit and the
// check-in audit see.
func ClientIP(r *http.Request) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	if !outpostVerified(r) {
		return peer
	}
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		first, _, _ := strings.Cut(fwd, ",")
		if first = strings.TrimSpace(first); first != "" {
			return first
		}
	}
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	return peer
}

// ValidatePIN checks the PIN based on the current mode.
// Per-student override: if a student has require_pin=1, their personal PIN
// is always required regardless of the global PIN mode.
// Returns (needsSetup bool, error string).
func (a *App) ValidatePIN(studentID, pin string) (bool, string) {
	mode := a.PinMode
	if mode == "" {
		mode = "off"
	}

	// Per-student override: if this student requires PIN, enforce admin-controlled personal PIN
	if studentID != "" && database.StudentRequiresPIN(a.DB, studentID) {
		expected, err := database.EnsureDailyStudentPin(a.DB, studentID)
		if err != nil || expected == "" {
			return false, "PIN system error"
		}
		if pin == "" {
			return false, "PIN is required"
		}
		if pin != expected {
			return false, "Invalid PIN"
		}
		return false, ""
	}

	switch mode {
	case "off":
		return false, ""
	case "center":
		if pin == "" {
			return false, "PIN is required"
		}
		if pin != a.EnsureDailyPIN() {
			return false, "Invalid PIN"
		}
		return false, ""
	case "per-student":
		// Legacy: treat as "off" — per-student is now handled by the override above
		return false, ""
	}
	return false, ""
}

// HandlePINCheck returns whether a PIN is required for a given student.
// It considers both center-wide PIN mode and per-student PIN override.
// GET /api/pin/check?student_id=S001
func (a *App) HandlePINCheck(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	studentName := r.URL.Query().Get("student_name")

	// Resolve student_id from name if needed
	if studentID == "" && studentName != "" {
		studentID = a.findStudentID(studentName)
	}

	pinMode := a.PinMode
	if pinMode == "" {
		pinMode = "off"
	}

	// PIN is required if center-wide mode is "center" OR the student is individually flagged
	needsPin := pinMode == "center"
	if !needsPin && studentID != "" {
		needsPin = database.StudentRequiresPIN(a.DB, studentID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"needs_pin": needsPin,
		"pin_mode":  pinMode,
	})
}

// HandleStudentPINSetup is disabled — PINs are now admin-controlled.
func (a *App) HandleStudentPINSetup(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "PINs are managed by the admin. Please ask the admin for your PIN."})
}

// HandleStudentPINReset regenerates the personal PIN for a flagged student and returns it.
func (a *App) HandleStudentPINReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		StudentID string `json:"student_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	pin, err := database.GenerateStudentPin(a.DB, req.StudentID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to regenerate PIN"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pin": pin})
}

// HandlePINModeChange changes the PIN mode and saves to config.json.
func (a *App) HandlePINModeChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		PinMode string `json:"pin_mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	switch req.PinMode {
	case "off", "center":
		a.PinMode = req.PinMode
		// Sync requirePIN for backward compatibility
		a.SetRequirePIN(req.PinMode == "center")
		// Save to config.json
		a.saveConfig()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pin_mode": req.PinMode})
	case "per-student":
		// Legacy: treat as "off"
		a.PinMode = "off"
		a.SetRequirePIN(false)
		a.saveConfig()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pin_mode": "off"})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid pin_mode. Use: off, center"})
	}
}

func (a *App) saveConfig() {
	// Read-modify-write so operator-set fields like outpost.sso_secret,
	// outpost.cloud_login_url, port, db_path, backup/export/
	// report dirs survive runtime updates. Previously this function
	// rebuilt Config from scratch with only 5 fields and wrote to a
	// hardcoded "config.json" regardless of where the live config lived
	// — so a single PIN-mode toggle would erase the operator's outpost
	// block.
	path := a.ConfigPath
	if path == "" {
		path = "config.json" // first-run / tests without explicit setup
	}
	var cfg models.Config
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	// Overwrite only the fields the runtime owns. Everything else
	// (Outpost, Port, DBPath, BackupDir, ExportDir, ReportDir)
	// is left as the operator wrote it.
	cfg.AppName = a.AppName
	cfg.DataDir = a.DataDir
	cfg.PinMode = a.PinMode
	cfg.Administrators = a.Administrators
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		log.Printf("Failed to marshal config: %v", err)
		return
	}
	// config.json may hold the outpost SSO secret, so it is written
	// owner-only. WriteFile keeps an existing file's mode, hence the
	// TightenFile (a no-op for symlinks, files owned by someone else and
	// on Windows).
	if err := os.WriteFile(path, data, 0o600); err != nil {
		log.Printf("Failed to write %s: %v", path, err)
		return
	}
	fsperm.TightenFile(path, fsperm.GroupOther)
}

// HandleStudentRequirePIN toggles the require_pin flag for a student.
func (a *App) HandleStudentRequirePIN(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		StudentID  string `json:"student_id"`
		RequirePIN bool   `json:"require_pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.StudentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	if err := database.SetStudentRequirePIN(a.DB, req.StudentID, req.RequirePIN); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	// Auto-generate PIN when flagging a student
	if req.RequirePIN {
		pin, err := database.EnsureDailyStudentPin(a.DB, req.StudentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to generate PIN"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pin": pin})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleAuditFlags returns flagged check-in audit records.
func (a *App) HandleAuditFlags(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" {
		from = time.Now().Format("2006-01-02")
	}
	if to == "" {
		to = from
	}
	flags, err := database.GetFlaggedAudits(a.DB, from, to)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if flags == nil {
		flags = []models.CheckinAudit{}
	}
	writeJSON(w, http.StatusOK, flags)
}

// HandleAuditDevices returns per-device check-in summary for a date.
func (a *App) HandleAuditDevices(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	summary, err := database.GetDeviceSummary(a.DB, date)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if summary == nil {
		summary = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, summary)
}

// HandleAuditDismiss dismisses an audit flag.
func (a *App) HandleAuditDismiss(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID int `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	if err := database.DismissAuditFlag(a.DB, req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandlePINChange allows the admin to set a custom PIN.
func (a *App) HandlePINChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.PIN) != 4 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "PIN must be 4 digits"})
		return
	}
	a.SetPIN(req.PIN)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pin": req.PIN})
}

func GetLocalIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

func GetMDNSHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return ""
	}
	hostname = strings.TrimSuffix(hostname, ".local")
	hostname = strings.TrimSuffix(hostname, ".")
	return strings.ToLower(hostname) + ".local"
}

func GenerateQR(content string) string {
	png, err := qrcode.Encode(content, qrcode.Medium, 256)
	if err != nil {
		log.Printf("QR generation failed: %v", err)
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

func NoCache(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		next(w, r)
	}
}

// AllowPrivateNetwork wraps a handler to:
//  1. Redirect .local mDNS hostname requests to the LAN IP. Chrome's PNA
//     blocks HTTP subresource loads when the hostname resolves to a "more
//     private" address space — both loopback (server machine) and local/private
//     (LAN clients). Redirecting page navigations to the IP ensures all
//     subsequent subresource loads use a consistent IP origin.
//  2. Set PNA headers and handle OPTIONS preflight for any remaining cases.
func AllowPrivateNetwork(next http.Handler) http.Handler {
	lanIP := GetLocalIP()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hostname, port, _ := net.SplitHostPort(r.Host)
		if hostname == "" {
			hostname = r.Host
		}

		// Redirect .local navigations to the LAN IP so subresources
		// load from a numeric IP origin, avoiding PNA address-space blocks.
		if strings.HasSuffix(hostname, ".local") && lanIP != "127.0.0.1" {
			if strings.Contains(r.Header.Get("Accept"), "text/html") {
				target := lanIP
				if port != "" {
					target = net.JoinHostPort(lanIP, port)
				}
				http.Redirect(w, r, "http://"+target+r.RequestURI, http.StatusTemporaryRedirect)
				return
			}
		}

		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
