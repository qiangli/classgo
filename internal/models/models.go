package models

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

type Administrator struct {
	Username string `json:"username"`
	Email    string `json:"email,omitempty"` // optional alias; enables web/SSO and email login
	Role     string `json:"role"`            // "admin" or "superadmin"
}

// AccountInfo holds multi-identity session data for the account switcher UI.
type AccountInfo struct {
	Identities  []AccountIdentity `json:"identities"`
	ActiveIndex int               `json:"active_index"`
}

// AccountIdentity is a template-friendly view of an auth.Identity.
type AccountIdentity struct {
	Username     string `json:"username"`
	Role         string `json:"role"`
	UserType     string `json:"user_type"`
	EntityID     string `json:"entity_id"`
	IsSuperAdmin bool   `json:"is_super_admin,omitempty"`
	DisplayName  string `json:"display_name"`
}

type Config struct {
	AppName        string          `json:"app_name"`
	DataDir        string          `json:"data_dir"`
	BackupDir      string          `json:"backup_dir,omitempty"` // directory for backup ZIP files
	ExportDir      string          `json:"export_dir,omitempty"` // directory for daily attendance exports
	ReportDir      string          `json:"report_dir,omitempty"` // directory for scheduled reports
	PinMode        string          `json:"pin_mode"`             // "off", "center", "per-student"
	Port           int             `json:"port,omitempty"`
	DBPath         string          `json:"db_path,omitempty"`
	Administrators []Administrator `json:"administrators,omitempty"`
	Outpost        OutpostConfig   `json:"outpost,omitempty"`
}

// OutpostConfig wires classgo into a local outpost agent for two
// orthogonal features that work together when classgo runs behind
// Outpost and cloudbox:
//
//   - SSO: when true, requests that arrive via the matrix tunnel
//     (identified by the X-Forwarded-Prefix header outpost stamps)
//     and carry a valid Outpost signature over the X-Periscope-User
//     email are auto-logged-in when classgo's roster or configured
//     administrator emails know that email. Lets a cloudbox-authenticated user reach classgo
//     without typing classgo's own password. Direct LAN/loopback
//     requests never carry these headers (outpost strips them
//     server-side), so this toggle is safe to leave on even when
//     classgo is also reachable on the LAN.
//
//   - Bottom-up provisioning: when AdminURL + ProvisioningToken are
//     set, classgo POSTs user grants to outpost on signup / admin-
//     create / import. outpost relays to cloudbox, which records a
//     sharee row so the granted user's cloudbox dashboard shows the
//     classgo tile. Use case: a teacher creates "alice@example.org" in
//     classgo, alice signs into cloudbox, sees the classgo tile,
//     clicks → lands logged-in via the SSO branch above.
//
// All fields are optional. With nothing set, classgo behaves
// identically to a build that doesn't know about outpost.
type OutpostConfig struct {
	// SSO gates the trusted-header middleware. Default on (nil pointer
	// = on, explicit false to disable). Safe to default on because the
	// middleware no-ops unless the request carries a valid HMAC
	// signature minted by outpost with the shared SSOSecret — a LAN
	// attacker without the secret can't forge it. When the operator
	// hasn't pasted the secret yet (SSOSecret empty), the middleware
	// also no-ops and existing classgo auth handles the request.
	SSO *bool `json:"sso,omitempty"`
	// SSOSecret is the HMAC key the operator pastes from `outpost apps
	// secret <name>`. Outpost stamps X-Outpost-Identity-Sig with this
	// secret on every proxied request; classgo verifies the signature
	// before trusting the signed X-Periscope-User. Empty disables SSO
	// authn (and logs a one-line bootstrap hint at startup) so the
	// trusted headers are ignored — closes the LAN spoof window that
	// the X-Forwarded-Prefix presence check alone wouldn't close.
	SSOSecret string `json:"sso_secret,omitempty"`
	// AdminURL is the outpost admin-UI listener — by convention
	// http://127.0.0.1:17777, which is what the provisioning relay
	// listens on. Empty → provisioning is disabled.
	AdminURL string `json:"admin_url,omitempty"`
	// AppName is the name this classgo is registered as in outpost's
	// AppRegistry (the `name` field on outpost's AppConfig). Default
	// derived from Config.AppName lowercased.
	AppName string `json:"app_name,omitempty"`
	// ProvisioningToken is the per-app bearer outpost auto-mints when
	// its admin UI flips "Trust cloudbox identity" on for this app.
	// Empty → provisioning is disabled.
	ProvisioningToken string `json:"provisioning_token,omitempty"`
	// CloudLoginURL is the absolute URL of this app's cloudbox tile
	// (e.g. "https://cloud.example.com/matrix/h/classroom/app/lern/"). When set,
	// entry.html renders a "Sign in with cloudbox" button that links
	// here — the user follows it, cloudbox prompts OAuth if needed,
	// and the user lands back here through outpost with SSO headers.
	// Empty hides the button (LAN-only deployments).
	//
	// For dev/test without a live cloudbox pairing, any reachable URL
	// works as a click-through fixture. Use a local test server to verify
	// the hyperlink. Automatic login requires the cloudbox round trip.
	CloudLoginURL string `json:"cloud_login_url,omitempty"`
}

// SSOOn reports whether the trusted-header SSO middleware should
// honor Remote-User on cloud-origin requests. Defaults to true when
// the field is absent so a fresh install picks up the secure default
// once the operator pastes the SSO secret.
func (oc OutpostConfig) SSOOn() bool { return oc.SSO == nil || *oc.SSO }

// SSOSecrets returns the configured HMAC secret(s). The field accepts a
// comma-separated list so one classgo instance can verify identities from
// more than one outpost tile — e.g. "lern" and "lern-admin", which each sign
// with their own per-app secret. A single value (the common case) yields a
// one-element slice. Whitespace and empty entries are dropped.
func (oc OutpostConfig) SSOSecrets() []string {
	var out []string
	for _, s := range strings.Split(oc.SSOSecret, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ProvisioningOn reports whether classgo should push user grants to
// outpost. Both AdminURL and ProvisioningToken must be set.
func (oc OutpostConfig) ProvisioningOn() bool {
	return strings.TrimSpace(oc.AdminURL) != "" && strings.TrimSpace(oc.ProvisioningToken) != ""
}

type CheckinAudit struct {
	ID           int    `json:"id"`
	AttendanceID int    `json:"attendance_id"`
	StudentName  string `json:"student_name"`
	StudentID    string `json:"student_id"`
	DeviceType   string `json:"device_type"`
	ClientIP     string `json:"client_ip"`
	Fingerprint  string `json:"fingerprint"`
	DeviceID     string `json:"device_id"`
	Action       string `json:"action"`
	CreatedAt    string `json:"created_at"`
	Flagged      bool   `json:"flagged"`
	FlagReason   string `json:"flag_reason"`
}

type Student struct {
	ID              string `json:"id"`
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	Grade           string `json:"grade"`
	School          string `json:"school"`
	ParentID        string `json:"parent_id"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	Address         string `json:"address"`
	Notes           string `json:"notes"`
	DOB             string `json:"dob"`
	Birthplace      string `json:"birthplace"`
	YearsInUS       string `json:"years_in_us"`
	FirstLanguage   string `json:"first_language"`
	PreviousSchools string `json:"previous_schools"`
	CoursesOutside  string `json:"courses_outside"`
	EnglishName     string `json:"english_name"`
	Package         string `json:"package"`
	Major           string `json:"major"`
	EnrollTerm      string `json:"enroll_term"`
	Graduation      string `json:"graduation"`
	ProfileStatus   string `json:"profile_status"`
	Active          bool   `json:"active"`
	Deleted         bool   `json:"deleted"`
	DeletedAt       string `json:"deleted_at,omitempty"`
	DeletedBy       string `json:"deleted_by,omitempty"`
	RequirePIN      bool   `json:"require_pin"`
	PersonalPIN     string `json:"personal_pin,omitempty"`
}

type Parent struct {
	ID        string `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Email2    string `json:"email2"`
	Phone2    string `json:"phone2"`
	Address   string `json:"address"`
	Notes     string `json:"notes"`
	Deleted   bool   `json:"deleted"`
	DeletedAt string `json:"deleted_at,omitempty"`
	DeletedBy string `json:"deleted_by,omitempty"`
}

type Teacher struct {
	ID        string   `json:"id"`
	FirstName string   `json:"first_name"`
	LastName  string   `json:"last_name"`
	Email     string   `json:"email"`
	Phone     string   `json:"phone"`
	Address   string   `json:"address"`
	Subjects  []string `json:"subjects"`
	Active    bool     `json:"active"`
	Deleted   bool     `json:"deleted"`
	DeletedAt string   `json:"deleted_at,omitempty"`
	DeletedBy string   `json:"deleted_by,omitempty"`
}

type Room struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Capacity  int    `json:"capacity"`
	Notes     string `json:"notes"`
	Deleted   bool   `json:"deleted"`
	DeletedAt string `json:"deleted_at,omitempty"`
	DeletedBy string `json:"deleted_by,omitempty"`
}

type Schedule struct {
	ID             string   `json:"id"`
	DayOfWeek      string   `json:"day_of_week"`
	StartTime      string   `json:"start_time"`
	EndTime        string   `json:"end_time"`
	TeacherID      string   `json:"teacher_id"`
	RoomID         string   `json:"room_id"`
	Subject        string   `json:"subject"`
	StudentIDs     []string `json:"student_ids"`
	EffectiveFrom  string   `json:"effective_from"`
	EffectiveUntil string   `json:"effective_until"`
	Type           string   `json:"type"` // "class", "office", "tutoring"
	Deleted        bool     `json:"deleted"`
	DeletedAt      string   `json:"deleted_at,omitempty"`
	DeletedBy      string   `json:"deleted_by,omitempty"`
}

type Attendance struct {
	ID              int        `json:"id"`
	StudentID       string     `json:"student_id"`
	StudentName     string     `json:"student_name"`
	UserType        string     `json:"user_type,omitempty"` // "student" (default) or "teacher"
	DeviceType      string     `json:"device_type"`
	CheckInTime     time.Time  `json:"-"`
	CheckOutTime    *time.Time `json:"-"`
	CheckInTimeStr  string     `json:"check_in_time"`
	CheckOutTimeStr string     `json:"check_out_time"`
	CheckInRaw      string     `json:"check_in_raw"`
	CheckOutRaw     string     `json:"check_out_raw"`
	Duration        string     `json:"duration"`
	DurationMinutes float64    `json:"duration_minutes"`
	Date            string     `json:"date"`
	Edited          bool       `json:"edited,omitempty"`
}

type TeacherAttendance struct {
	ID              int        `json:"id"`
	TeacherID       string     `json:"teacher_id"`
	TeacherName     string     `json:"teacher_name"`
	DeviceType      string     `json:"device_type"`
	CheckInTime     time.Time  `json:"-"`
	CheckOutTime    *time.Time `json:"-"`
	CheckInTimeStr  string     `json:"check_in_time"`
	CheckOutTimeStr string     `json:"check_out_time"`
	CheckInRaw      string     `json:"check_in_raw"`
	CheckOutRaw     string     `json:"check_out_raw"`
	Duration        string     `json:"duration"`
	DurationMinutes float64    `json:"duration_minutes"`
	Date            string     `json:"date"`
}

type AdminData struct {
	AppName       string
	PIN           string
	RequirePIN    bool
	QRDataURIIP   template.URL
	QRDataURIMDNS template.URL
	ServerURLIP   string
	ServerURLMDNS string
	Attendees     []Attendance
	Count         int
	Date          string
	IsSuperAdmin  bool
	Accounts      *AccountInfo
	// BasePrefix is the public mount prefix the page should use when
	// constructing relative paths — derived from the X-Forwarded-Prefix
	// header that outpost stamps on cloud-tunnel requests. Empty
	// X-Forwarded-Prefix → "/" (direct LAN access). Otherwise
	// "/h/<host>/app/<name>/" so a `<base href>` and bare relative
	// fetch URLs resolve correctly through the outpost+cloudbox proxy.
	// Templates emit `<base href="{{.BasePrefix}}">` and drop the
	// leading slash from asset and fetch paths; absolute Location
	// headers are rewritten by outpost itself.
	BasePrefix string
}

type CheckInPageData struct {
	AppName       string
	QRDataURIIP   template.URL
	QRDataURIMDNS template.URL
	ServerURLIP   string
	ServerURLMDNS string
	// BasePrefix: see the same-named field on AdminData.
	BasePrefix string
	// FromCloud is true when the request came through outpost+cloudbox
	// (X-Forwarded-Prefix is set). entry.html hides the kiosk-style
	// Check In tab in that case — physical check-in only makes sense
	// from a device on the LAN, not from a remote browser.
	FromCloud bool
	// NoAutofillToken is a per-render random suffix appended to the
	// login email input's name attribute. Stops browsers and password
	// managers from offering autofill suggestions keyed off the field
	// name across visits.
	NoAutofillToken string
	// CloudLoginURL is OutpostConfig.CloudLoginURL passed through to
	// the template. When non-empty, entry.html renders a "Sign in with
	// cloudbox" button above the local email/password form. Empty →
	// button hidden (LAN-only deployment, or operator hasn't pasted
	// the cloudbox tile URL into config yet).
	CloudLoginURL string
}

// Scope constants for task items.
const (
	ScopeCenter   = 1 // center-wide: applies to all students
	ScopeClass    = 2 // class-scoped: applies to students in a schedule
	ScopePersonal = 3 // personal: applies to one student
)

// Task type constants.
const (
	TaskTypeTodo     = "todo"     // required signoff at checkout (done/undone, must pick)
	TaskTypeTask     = "task"     // optional completion checkbox, won't block checkout
	TaskTypeReminder = "reminder" // info only, no action needed
)

// TaskItem is the unified task/tracker item model.
type TaskItem struct {
	ID          int    `json:"id"`
	Scope       int    `json:"scope"`
	ScheduleID  string `json:"schedule_id"`
	StudentID   string `json:"student_id"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Notes       string `json:"notes"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	Priority    string `json:"priority"`
	Recurrence  string `json:"recurrence"`
	Category    string `json:"category"`
	Criteria    string `json:"criteria,omitempty"`
	GroupID     string `json:"group_id,omitempty"`
	GroupOrder  int    `json:"group_order,omitempty"`
	CreatedBy   string `json:"created_by"`
	OwnerType   string `json:"owner_type"`
	Completed   bool   `json:"completed"`
	CompletedAt string `json:"completed_at"`
	CompletedBy string `json:"completed_by"`
	Active      bool   `json:"active"`
	Deleted     bool   `json:"deleted"`
	DeletedAt   string `json:"deleted_at,omitempty"`
	DeletedBy   string `json:"deleted_by,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// RequiresSignoff returns true if this item type blocks checkout.
func (t TaskItem) RequiresSignoff() bool {
	return t.Type == TaskTypeTodo
}

// ScopeLabel returns a human-readable label for the item's scope.
func (t TaskItem) ScopeLabel() string {
	switch t.Scope {
	case ScopeCenter:
		return "center"
	case ScopeClass:
		return "class"
	case ScopePersonal:
		return "personal"
	}
	return "unknown"
}

// TrackerItem is a backward-compatible alias for center-scoped TaskItem.
type TrackerItem = TaskItem

// StudentTrackerItem is a backward-compatible alias for personal-scoped TaskItem.
type StudentTrackerItem = TaskItem

type TrackerResponse struct {
	ID           int    `json:"id"`
	StudentID    string `json:"student_id"`
	StudentName  string `json:"student_name"`
	ItemType     string `json:"item_type"`
	ItemID       int    `json:"item_id"`
	ItemName     string `json:"item_name"`
	Status       string `json:"status"`
	Notes        string `json:"notes"`
	ResponseDate string `json:"response_date"`
	AttendanceID int    `json:"attendance_id"`
	RespondedAt  string `json:"responded_at"`
	RespondedBy  string `json:"responded_by,omitempty"`
	DueDate      string `json:"due_date,omitempty"`
	IsLate       bool   `json:"is_late,omitempty"`
}

type DueItem struct {
	Scope           int    `json:"scope"`
	ItemType        string `json:"item_type"`
	ItemID          int    `json:"item_id"`
	Type            string `json:"type"`
	Name            string `json:"name"`
	Priority        string `json:"priority"`
	Category        string `json:"category"`
	EndDate         string `json:"end_date"`
	Recurrence      string `json:"recurrence"`
	RequiresSignoff bool   `json:"requires_signoff"`
	GroupID         string `json:"group_id,omitempty"`
	GroupOrder      int    `json:"group_order,omitempty"`
	Blocked         bool   `json:"blocked,omitempty"`
}

// TaskGroup holds metadata for a group of related task items.
type TaskGroup struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	MinRequired  *int   `json:"min_required"` // nil=all required
	EnforceOrder bool   `json:"enforce_order"`
}

type ProgressStats struct {
	StudentID   string  `json:"student_id"`
	StudentName string  `json:"student_name"`
	TotalItems  int     `json:"total_items"`
	DoneCount   int     `json:"done_count"`
	NotDone     int     `json:"not_done_count"`
	Completion  float64 `json:"completion_pct"`
}

type DashboardData struct {
	AppName  string
	UserType string
	EntityID string
	UserName string
	Date     string
	Accounts *AccountInfo
	// IsAdmin gates the "Admin" shortcut card on the home page — true when
	// the active session has the admin role.
	IsAdmin bool
	// BasePrefix: see the same-named field on AdminData.
	BasePrefix string
}

// ParseTimestamp handles timestamps from modernc.org/sqlite.
// SQLite stores local time via datetime('now','localtime'), but the driver
// returns it as RFC3339 with a "Z" suffix (e.g. "2006-01-02T15:04:05Z").
// The "Z" is misleading — the value is already local time, not UTC.
// We strip the timezone indicator and parse as local time.
func ParseTimestamp(s string) (time.Time, error) {
	s = strings.ReplaceAll(s, "T", " ")
	s = strings.TrimSuffix(s, "Z")
	if idx := strings.LastIndexAny(s, "+-"); idx > 10 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	return time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
}

func FormatDuration(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// TimeOff represents a time-off entry (holiday, sick, personal) for any user type.
type TimeOff struct {
	ID           int     `json:"id"`
	UserID       string  `json:"user_id"`
	UserType     string  `json:"user_type"`
	Date         string  `json:"date"`
	Type         string  `json:"type"`          // holiday, sick, personal
	ScheduleType string  `json:"schedule_type"` // "" = all, "office", "tutoring", "class"
	Hours        float64 `json:"hours"`         // 0 = full day
	Notes        string  `json:"notes"`
	CreatedBy    string  `json:"created_by"`
	CreatedAt    string  `json:"created_at"`
}

// NamelistEntry is a parsed row from a namelist .xls file.
type NamelistEntry struct {
	RowIndex    int    `json:"row_index"`
	GroupLabel  string `json:"group_label"`
	StudentName string `json:"student_name"`
	EnglishName string `json:"english_name"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	School      string `json:"school"`
	Grade       string `json:"grade"`
	Package     string `json:"package"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	ParentName  string `json:"parent_name"`
	ParentEmail string `json:"parent_email"`
	ParentPhone string `json:"parent_phone"`
	Address     string `json:"address"`
	Major       string `json:"major"`
	EnrollTerm  string `json:"enroll_term"`
	Graduation  string `json:"graduation"`
}

// NamelistConflict describes a namelist entry that matches an existing student but with differences.
type NamelistConflict struct {
	Entry       NamelistEntry `json:"entry"`
	ExistingID  string        `json:"existing_id"`
	Existing    Student       `json:"existing"`
	Differences []string      `json:"differences"`
}

// NamelistPreview is the result of previewing a namelist import.
type NamelistPreview struct {
	Filename   string             `json:"filename"`
	NewEntries []NamelistEntry    `json:"new_entries"`
	Matches    []NamelistEntry    `json:"matches"`
	Conflicts  []NamelistConflict `json:"conflicts"`
	TotalRows  int                `json:"total_rows"`
}

// NamelistImportResult is the result of executing a namelist import.
type NamelistImportResult struct {
	StudentsInserted int `json:"students_inserted"`
	StudentsMerged   int `json:"students_merged"`
	StudentsSkipped  int `json:"students_skipped"`
	ParentsCreated   int `json:"parents_created"`
	ParentsUpdated   int `json:"parents_updated"`
}
