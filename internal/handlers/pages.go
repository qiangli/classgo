package handlers

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"time"

	"classgo/internal/database"
	"classgo/internal/models"
)

func (a *App) HandleSchedulePage(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/admin#schedule", http.StatusFound)
}

// Keep old /schedule path working — redirect to new location.
func (a *App) HandleScheduleRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/admin/schedule", http.StatusMovedPermanently)
}

// HandleHome serves the Safari-style start page for regular users.
// If not authenticated, falls back to showing the login form.
func (a *App) HandleHome(w http.ResponseWriter, r *http.Request) {
	sess := a.GetSession(r)
	if sess == nil {
		// Not logged in — show the entry page with login form
		ipURL := fmt.Sprintf("http://%s:8080", GetLocalIP())
		mdnsURL := fmt.Sprintf("http://%s:8080", GetMDNSHostname())
		data := models.CheckInPageData{
			AppName:         a.AppName,
			ServerURLIP:     ipURL,
			ServerURLMDNS:   mdnsURL,
			BasePrefix:      BasePrefix(r),
			FromCloud:       IsCloudRequest(r),
			NoAutofillToken: randomToken(16),
			CloudLoginURL:   a.Outpost.CloudLoginURL,
		}
		a.Tmpl.ExecuteTemplate(w, "entry.html", data)
		return
	}
	// /home is the shared landing page for every authenticated user,
	// admins included. Admins simply see extra app tiles (Admin, Mobile,
	// Kiosk) rendered by home.html; the admin surface is reached from the
	// Admin tile rather than by auto-bouncing this route.
	name, _ := a.lookupEntity(sess.EntityID)
	if name == "" {
		name = sess.Username
	}

	data := models.DashboardData{
		AppName:    a.AppName,
		UserType:   sess.UserType,
		EntityID:   sess.EntityID,
		UserName:   name,
		Date:       time.Now().Format("Monday, January 2, 2006"),
		Accounts:   a.GetAccountInfo(r),
		IsAdmin:    sess.Role == "admin",
		BasePrefix: BasePrefix(r),
	}
	a.Tmpl.ExecuteTemplate(w, "home.html", data)
}

func (a *App) HandleMobile(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	// Cloud-tunnel auto-login bounce. When SSO minted a session for this
	// caller (via outpost_sso.go) the login form is meaningless — send
	// them to /home unconditionally. The tile picks the surface: the
	// "lern" cloudbox tile opens at "/" and lands on /home (user
	// dashboard) even for admin role — its /admin path is lan-only (404'd
	// over the tunnel by outpost), so admins must use the separate
	// "lern-admin" tile (index_path=/admin, admin paths allowed over
	// cloud). LAN-direct callers keep the kiosk-style entry page even with
	// a session — a teacher who's logged in for admin tasks may still want
	// one-tap check-in from the front-desk tablet.
	if IsCloudRequest(r) {
		if sess := a.GetSession(r); sess != nil {
			http.Redirect(w, r, PrefixPath(r, "/home"), http.StatusFound)
			return
		}
	}
	ipURL := fmt.Sprintf("http://%s:8080", GetLocalIP())
	mdnsURL := fmt.Sprintf("http://%s:8080", GetMDNSHostname())
	data := models.CheckInPageData{
		AppName:         a.AppName,
		ServerURLIP:     ipURL,
		ServerURLMDNS:   mdnsURL,
		BasePrefix:      BasePrefix(r),
		FromCloud:       IsCloudRequest(r),
		NoAutofillToken: randomToken(16),
		CloudLoginURL:   a.Outpost.CloudLoginURL,
	}
	a.Tmpl.ExecuteTemplate(w, "entry.html", data)
}

func (a *App) HandleKiosk(w http.ResponseWriter, r *http.Request) {
	// Kiosk is a LAN-only front-desk surface (QR codes + local check-in). The
	// cloud-tunnel rejection is enforced by RequireLAN at the route wiring in
	// main.go, so this handler only ever runs for LAN-direct callers.
	ipURL := fmt.Sprintf("http://%s:8080", GetLocalIP())
	mdnsURL := fmt.Sprintf("http://%s:8080", GetMDNSHostname())
	data := models.CheckInPageData{
		AppName:       a.AppName,
		QRDataURIIP:   template.URL(GenerateQR(ipURL)),
		QRDataURIMDNS: template.URL(GenerateQR(mdnsURL)),
		ServerURLIP:   ipURL,
		ServerURLMDNS: mdnsURL,
		BasePrefix:    BasePrefix(r),
	}
	a.Tmpl.ExecuteTemplate(w, "kiosk.html", data)
}

func (a *App) HandleDirectory(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/admin#data", http.StatusFound)
}

func (a *App) HandleAdmin(w http.ResponseWriter, r *http.Request) {
	pin := a.EnsureDailyPIN()
	ipURL := fmt.Sprintf("http://%s:8080", GetLocalIP())
	mdnsURL := fmt.Sprintf("http://%s:8080", GetMDNSHostname())

	attendees, err := database.TodayAttendees(a.DB)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		log.Printf("Error fetching attendees: %v", err)
		return
	}

	sess := a.GetSession(r)

	data := models.AdminData{
		AppName:       a.AppName,
		PIN:           pin,
		RequirePIN:    a.RequirePIN(),
		QRDataURIIP:   template.URL(GenerateQR(ipURL)),
		QRDataURIMDNS: template.URL(GenerateQR(mdnsURL)),
		ServerURLIP:   ipURL,
		ServerURLMDNS: mdnsURL,
		Attendees:     attendees,
		Count:         len(attendees),
		Date:          time.Now().Format("Monday, January 2, 2006"),
		// Superadmin is LAN-only: over the cloud tunnel the page offers no
		// superadmin controls, whatever the session.
		IsSuperAdmin: sess != nil && sess.IsSuperAdmin && !IsCloudRequest(r),
		Accounts:     a.GetAccountInfo(r),
		BasePrefix:   BasePrefix(r),
	}
	a.Tmpl.ExecuteTemplate(w, "admin.html", data)
}
