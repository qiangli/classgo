package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"classgo/internal/auth"
	"classgo/internal/handlers"
	"classgo/internal/scheduler"

	"github.com/go-co-op/gocron/v2"
)

// recordingRouteMux records the owner at the registration call site and serves
// the requests through the same ServeMux used in production.
type recordingRouteMux struct {
	mux   *http.ServeMux
	files map[string]string
}

func (m *recordingRouteMux) Handle(pattern string, handler http.Handler) {
	m.record(pattern)
	m.mux.Handle(pattern, handler)
}

func (m *recordingRouteMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.record(pattern)
	m.mux.HandleFunc(pattern, handler)
}

func (m *recordingRouteMux) record(pattern string) {
	_, file, _, _ := runtime.Caller(2)
	if strings.HasSuffix("/"+filepath.ToSlash(file), "/internal/scheduler/scheduler.go") {
		// The scheduler package supplies its own monitor endpoints. The
		// feature file mounting that monitor owns those endpoints.
		_, file, _, _ = runtime.Caller(3)
	}
	m.files[pattern] = filepath.Base(file)
}

func TestRouteMatrix(t *testing.T) {
	type response struct {
		Status       int     `json:"status"`
		Location     *string `json:"location"`
		CacheControl *string `json:"cacheControl"`
		ContentType  *string `json:"contentType"`
	}
	var golden []struct {
		Route     string   `json:"route"`
		App       string   `json:"app"`
		LAN       response `json:"lan"`
		Forwarded response `json:"forwarded"`
	}
	data, err := os.ReadFile("e2e/golden/route-matrix.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	appFiles := map[string]string{
		"A": "routes_shell.go",
		"B": "routes_checkin.go",
		"C": "routes_attendance.go",
		"D": "routes_tasks.go",
		"E": "routes_schedule.go",
		"F": "routes_people.go",
		"G": "routes_data.go",
		"H": "routes_reports.go",
	}

	app, cleanup := setupTest(t)
	t.Cleanup(cleanup)
	app.Sessions = auth.NewSessionStore()
	recording := &recordingRouteMux{mux: http.NewServeMux(), files: make(map[string]string)}
	if err := app.RegisterRoutes(recording, staticFS); err != nil {
		t.Fatal(err)
	}
	sched, err := gocron.NewScheduler()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sched.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	monitor := scheduler.NewHandler(sched)
	t.Cleanup(monitor.Shutdown)
	app.RegisterSchedulerRoutes(recording, monitor)
	handler := handlers.AllowPrivateNetwork(app.OutpostSSO(recording.mux))

	seen := make(map[string]bool, len(golden))
	for _, entry := range golden {
		if seen[entry.Route] {
			t.Errorf("duplicate golden route %q", entry.Route)
		}
		seen[entry.Route] = true
		wantFile, ok := appFiles[entry.App]
		if !ok {
			t.Errorf("%s: unknown golden app %q", entry.Route, entry.App)
		} else if gotFile := recording.files[entry.Route]; gotFile != wantFile {
			t.Errorf("%s: registration file = %q, want %q for app %s", entry.Route, gotFile, wantFile, entry.App)
		}

		for _, venue := range []struct {
			name   string
			prefix string
			want   response
		}{
			{name: "LAN", want: entry.LAN},
			{name: "forwarded", prefix: "/h/e2e/app/lern", want: entry.Forwarded},
		} {
			t.Run(venue.name+entry.Route, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, entry.Route, nil)
				if venue.prefix != "" {
					req.Header.Set("X-Forwarded-Prefix", venue.prefix)
				}
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, req)
				resp := recorder.Result()
				defer resp.Body.Close()
				if resp.StatusCode != venue.want.Status {
					t.Errorf("status = %d, want %d", resp.StatusCode, venue.want.Status)
				}
				checkRouteHeader(t, resp.Header, "Location", venue.want.Location)
				checkRouteHeader(t, resp.Header, "Cache-Control", venue.want.CacheControl)
				checkRouteHeader(t, resp.Header, "Content-Type", venue.want.ContentType)
			})
		}
	}
	for pattern, file := range recording.files {
		if !seen[pattern] {
			t.Errorf("unexpected route %q registered by %s", pattern, file)
		}
	}
}

func checkRouteHeader(t *testing.T, headers http.Header, name string, want *string) {
	t.Helper()
	if want == nil {
		if values := headers.Values(name); len(values) != 0 {
			t.Errorf("%s = %q, want absent", name, values)
		}
		return
	}
	if values := headers.Values(name); len(values) != 1 || values[0] != *want {
		t.Errorf("%s = %q, want %q", name, values, *want)
	}
}
