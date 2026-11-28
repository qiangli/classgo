// Command harness is the surface tooling of the schedule-timeoff shapeware
// surface. It is never built into the classgo binary: the surface's dag.md
// build step compiles it, from this folder only, against the implementation
// under grade (a Go overlay places it inside that module, so the checkout is
// not written to and no file of the checkout joins this package).
//
// It builds ClassGo's production HTTP handler on a fresh SQLite file in a new
// temporary directory (database.OpenDB, database.MigrateDB, then
// App.RegisterRoutes on a new ServeMux, wrapped as main.go wraps it), and
// sends it in-process requests (net/http/httptest) to the four staff time-off
// routes. A caller is a session minted directly in the app's in-memory session
// store, the way ClassGo's own Go tests mint one; nothing logs in, no
// password or credential exists, and nothing listens on a port.
//
//	harness run SCENARIO                      run SCENARIO's steps in order on one fresh database
//	harness request CALLER METHOD PATH [BODY] one request on a fresh, empty database
//
// The scenario format and the output rules are in ../CONTRACT.md ("Input: the
// scenario file", "Output rules"). A scenario holds requests only, never SQL,
// and every PATH must be one of the four time-off routes.
//
// It never opens ~/.classgo, a config.json, a real data folder, the network
// or any file but the scenario and its own temporary directory.
package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing/fstest"

	"classgo/internal/auth"
	"classgo/internal/database"
	"classgo/internal/handlers"
)

const usage = "usage: timeoff run SCENARIO | request CALLER METHOD PATH [BODY] | gotest PKG NAME"

// routes are the only paths a step may name (the part before any "?").
var routes = map[string]bool{
	"/api/v1/timeoff":           true,
	"/api/v1/timeoff/save":      true,
	"/api/v1/timeoff/delete":    true,
	"/api/dashboard/my-timeoff": true,
}

var (
	callerRe = regexp.MustCompile(`^(anon|stale|admin|(admin|teacher|student|parent):[A-Za-z0-9_-]+)$`)
	methodRe = regexp.MustCompile(`^[A-Z]+$`)
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}`)
)

// step is one parsed scenario line: a request, or "rows".
type step struct {
	rows   bool
	caller string
	method string
	target string
	body   string
}

func main() {
	// Handlers and the migration may log; the report is the only output.
	log.SetOutput(io.Discard)
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	switch {
	case len(args) == 2 && args[0] == "run":
		b, err := os.ReadFile(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: read scenario: %v\n", err)
			return 1
		}
		steps, err := parse(string(b))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: scenario %s\n", err)
			return 1
		}
		return execute(steps)
	case (len(args) == 4 || len(args) == 5) && args[0] == "request":
		s := step{caller: args[1], method: args[2], target: args[3]}
		if len(args) == 5 {
			s.body = args[4]
		}
		if err := check(s); err != nil {
			fmt.Fprintf(os.Stderr, "error: request: %v\n", err)
			return 1
		}
		return execute([]step{s})
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
}

// parse reads every line before anything runs: a scenario with one bad line
// runs nothing.
func parse(text string) ([]step, error) {
	var steps []step
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimRight(sc.Text(), " \t\r")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if trimmed == "rows" {
			steps = append(steps, step{rows: true})
			continue
		}
		parts := strings.SplitN(trimmed, " ", 4)
		if len(parts) < 3 {
			return nil, fmt.Errorf("line %d: want CALLER METHOD PATH [BODY] or rows", n)
		}
		s := step{caller: parts[0], method: parts[1], target: parts[2]}
		if len(parts) == 4 {
			s.body = parts[3]
		}
		if err := check(s); err != nil {
			return nil, fmt.Errorf("line %d: %v", n, err)
		}
		steps = append(steps, s)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("has no steps")
	}
	return steps, nil
}

func check(s step) error {
	if !callerRe.MatchString(s.caller) {
		return fmt.Errorf("unknown caller %q", s.caller)
	}
	if !methodRe.MatchString(s.method) {
		return fmt.Errorf("bad method %q", s.method)
	}
	path := s.target
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	if !routes[path] {
		return fmt.Errorf("%s is not a time-off route", path)
	}
	return nil
}

func execute(steps []step) int {
	dir, err := os.MkdirTemp("", "timeoff-harness-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: temp dir: %v\n", err)
		return 1
	}
	defer os.RemoveAll(dir)

	db, err := database.OpenDB(dir + "/classgo.db")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: open db: %v\n", err)
		return 1
	}
	defer db.Close()
	if err := database.MigrateDB(db); err != nil {
		fmt.Fprintf(os.Stderr, "error: migrate: %v\n", err)
		return 1
	}

	app := &handlers.App{
		DB:       db,
		AppName:  "ClassGo",
		DataDir:  dir,
		PinMode:  "off",
		Sessions: auth.NewSessionStore(),
	}
	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, fstest.MapFS{"static/empty.txt": {}}); err != nil {
		fmt.Fprintf(os.Stderr, "error: routes: %v\n", err)
		return 1
	}
	// The same chain main.go serves (both are no-ops with no outpost block).
	var h http.Handler = mux
	h = app.OutpostSSO(h)
	h = handlers.AllowPrivateNetwork(h)

	tokens := map[string]string{}
	for _, s := range steps {
		if s.rows {
			if err := printRows(db); err != nil {
				fmt.Fprintf(os.Stderr, "error: rows: %v\n", err)
				return 1
			}
			continue
		}
		send(h, app, tokens, s)
	}
	return 0
}

// token returns the session token of a caller, minted once per run.
func token(app *handlers.App, tokens map[string]string, caller string) string {
	if t, ok := tokens[caller]; ok {
		return t
	}
	var t string
	switch {
	case caller == "anon":
		t = ""
	case caller == "stale":
		t = "stale-token-in-no-session"
	case caller == "admin":
		t = app.Sessions.Create("frontdesk", "admin", "", "")
	default:
		kind, id, _ := strings.Cut(caller, ":")
		if kind == "admin" {
			t = app.Sessions.Create("admin-"+id, "admin", "", id)
		} else {
			t = app.Sessions.Create(strings.ToLower(id), "user", kind, id)
		}
	}
	tokens[caller] = t
	return t
}

func send(h http.Handler, app *handlers.App, tokens map[string]string, s step) {
	var body io.Reader
	if s.body != "" {
		body = strings.NewReader(s.body)
	}
	req := httptest.NewRequest(s.method, s.target, body)
	if s.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if t := token(app, tokens, s.caller); t != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: t})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	res := w.Result()

	ctype := res.Header.Get("Content-Type")
	if i := strings.IndexByte(ctype, ';'); i >= 0 {
		ctype = ctype[:i]
	}
	ctype = strings.ToLower(strings.TrimSpace(ctype))
	if ctype == "" {
		ctype = "-"
	}
	fmt.Printf("> %s %s %s\n", s.caller, s.method, s.target)
	fmt.Printf("%d %s\n", res.StatusCode, ctype)
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		loc := res.Header.Get("Location")
		if loc == "" {
			loc = "-"
		}
		fmt.Printf("-> %s\n", loc)
	}
	raw := w.Body.Bytes()
	switch ctype {
	case "application/json":
		fmt.Println(compact(raw))
	case "text/plain":
		if t := strings.TrimSpace(string(raw)); t != "" {
			fmt.Println(t)
		}
	}
}

// compact prints a JSON reply on one line, object keys sorted, numbers as
// sent, and every non-empty created_at value that is a date and time replaced
// by "<datetime>".
func compact(raw []byte) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "error: the reply is not JSON"
	}
	v = mask(v)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "error: the reply is not JSON"
	}
	return strings.TrimSpace(buf.String())
}

func mask(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if s, ok := x.(string); ok && k == "created_at" && dateRe.MatchString(s) {
				t[k] = "<datetime>"
			} else {
				t[k] = mask(x)
			}
		}
	case []any:
		for i := range t {
			t[i] = mask(t[i])
		}
	}
	return v
}

// printRows prints the timeoff table, by id: "rows: N", then one line per row.
func printRows(db *sql.DB) error {
	rs, err := db.Query(`SELECT id, user_id, user_type, date, type, schedule_type, hours, notes, created_by FROM timeoff ORDER BY id`)
	if err != nil {
		return err
	}
	defer rs.Close()
	var lines []string
	for rs.Next() {
		var id int64
		var userID, userType, date, typ, sched string
		var hours float64
		var notes, createdBy sql.NullString
		if err := rs.Scan(&id, &userID, &userType, &date, &typ, &sched, &hours, &notes, &createdBy); err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("row %d user_id=%s user_type=%s date=%s type=%s schedule_type=%s hours=%s notes=%s created_by=%s",
			id, strconv.Quote(userID), strconv.Quote(userType), strconv.Quote(date), strconv.Quote(typ), strconv.Quote(sched),
			strconv.FormatFloat(hours, 'g', -1, 64), nullable(notes), nullable(createdBy)))
	}
	if err := rs.Err(); err != nil {
		return err
	}
	fmt.Printf("rows: %d\n", len(lines))
	for _, l := range lines {
		fmt.Println(l)
	}
	return nil
}

func nullable(s sql.NullString) string {
	if !s.Valid {
		return "NULL"
	}
	return strconv.Quote(s.String)
}
