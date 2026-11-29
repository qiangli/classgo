package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"classgo/internal/auth"
	"classgo/internal/users"
)

// HandleAccountList returns all identities in the current session.
func (a *App) HandleAccountList(w http.ResponseWriter, r *http.Request) {
	token := auth.GetSessionToken(r)
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Not authenticated"})
		return
	}
	sess, ok := a.Sessions.Get(token)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Session expired"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"identities":   sess.Identities,
		"active_index": sess.ActiveIndex,
	})
}

// HandleAccountSwitch switches the active identity.
func (a *App) HandleAccountSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := auth.GetSessionToken(r)
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Not authenticated"})
		return
	}

	var req struct {
		Index int `json:"index"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	if err := a.Sessions.SwitchIdentity(token, req.Index); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	sess, _ := a.Sessions.Get(token)
	active := sess.Active()
	redirect := "/home"
	if active.Role == "admin" {
		redirect = "/admin"
	} else if active.Role == "guest" {
		redirect = "/kiosk"
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "active": active, "redirect": PrefixPath(r, redirect)})
}

// HandleAccountRemove removes an identity from the session.
func (a *App) HandleAccountRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := auth.GetSessionToken(r)
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Not authenticated"})
		return
	}

	var req struct {
		Index int `json:"index"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	hasMore, err := a.Sessions.RemoveIdentity(token, req.Index)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if !hasMore {
		// Last identity removed — clear the session cookie.
		auth.ClearSessionCookie(w)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect": PrefixPath(r, auth.LoginPath)})
		return
	}
	sess, _ := a.Sessions.Get(token)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"identities":   sess.Identities,
		"active_index": sess.ActiveIndex,
	})
}

// HandleAccountAdd authenticates and adds a new identity to the existing session.
func (a *App) HandleAccountAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := auth.GetSessionToken(r)
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Not authenticated"})
		return
	}
	if _, ok := a.Sessions.Get(token); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Session expired"})
		return
	}

	var req struct {
		Type     string `json:"type"`      // "admin", "user", or "guest"
		Username string `json:"username"`  // for admin login
		EntityID string `json:"entity_id"` // for user login
		Password string `json:"password"`  // for admin or user login
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	clientIP := ClientIP(r)

	switch req.Type {
	case "guest":
		id := auth.GuestIdentity()
		idx, err := a.Sessions.AddIdentity(token, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		a.Sessions.SwitchIdentity(token, idx)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "index": idx, "redirect": PrefixPath(r, "/kiosk")})

	case "admin":
		// Admin sign-in is LAN-only, like /admin/api/login: over the cloud
		// tunnel an admin identity comes only from Outpost SSO.
		if IsCloudRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Admin sign-in is available on the local network only"})
			return
		}
		if req.Username == "" || req.Password == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Username and password required"})
			return
		}
		osUser, adminRole, limiterKey := a.resolveAdminAccount(req.Username)
		if adminRole == "" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Not authorized as administrator"})
			return
		}
		// The same lockout as /admin/api/login, keyed on the matched
		// account's stable key, so the two share one budget per account
		// and address whichever form of the name or alias is typed.
		att, locked := a.beginLogin(w, limiterKey, clientIP)
		if locked {
			return
		}
		defer att.End()
		if err := auth.Authenticate(osUser, req.Password); err != nil {
			att.Fail()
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
		idx, err := a.Sessions.AddIdentity(token, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		a.Sessions.SwitchIdentity(token, idx)
		log.Printf("Account add (admin): %s (role: %s)", req.Username, adminRole)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "index": idx, "redirect": PrefixPath(r, "/admin")})

	case "user":
		if req.EntityID == "" || req.Password == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "ID and password required"})
			return
		}
		username := strings.ToLower(req.EntityID)
		// The same lockout as /api/login (userLimiterKey): a known
		// account's budget is shared whether it is reached by email
		// there or by id here; unknown ids count as failures too.
		limiterKey := userLimiterKey(a.canonicalAccountID(req.EntityID), req.EntityID)
		att, locked := a.beginLogin(w, limiterKey, clientIP)
		if locked {
			return
		}
		defer att.End()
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
		userType := a.detectUserType(req.EntityID)
		displayName := user.Nickname
		if displayName == "" {
			displayName, _ = a.lookupEntity(req.EntityID)
		}
		id := auth.Identity{
			Username:    username,
			Role:        "user",
			UserType:    userType,
			EntityID:    req.EntityID,
			DisplayName: displayName,
		}
		idx, err := a.Sessions.AddIdentity(token, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		a.Sessions.SwitchIdentity(token, idx)
		log.Printf("Account add (user): %s (%s, %s)", displayName, username, userType)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "index": idx, "redirect": PrefixPath(r, "/home")})

	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid type, must be 'admin', 'user', or 'guest'"})
	}
}

// beginLogin reserves a credential check on key and clientIP with the
// LoginLimiter (LoginLimiter.Begin): attempts on one (account, address) pair
// run one at a time, each seeing the outcome of the one before. When the pair
// is locked it writes 429 with Retry-After and returns locked; the caller must
// then stop. Otherwise the caller records the outcome on the attempt (Fail or
// Succeed) and defers its End.
func (a *App) beginLogin(w http.ResponseWriter, key, clientIP string) (att *LoginAttempt, locked bool) {
	if a.LoginLimiter == nil {
		return nil, false
	}
	att, retryAfter := a.LoginLimiter.Begin(key, clientIP)
	if retryAfter <= 0 {
		return att, false
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "Too many failed attempts. Please try again later."})
	return nil, true
}
