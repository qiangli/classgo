// Command harness is the surface tooling of the platform-upgrade-migration
// shapeware surface. It is never built into the classgo binary: the surface's
// dag.md build step compiles it, from this folder, against the implementation
// under grade (a Go overlay places it inside that module, so the checkout is
// not written to).
//
// It runs ClassGo's production boot order (database.MigrateDB, then
// database.SeedSampleData) on a fresh SQLite file in a new temporary
// directory, loaded from a synthetic SQL fixture, and prints a stable report.
// The output rules are in ../CONTRACT.md ("Commands", "Output rules").
//
//	harness upgrade FIXTURE [--rows]    load FIXTURE, then MigrateDB, then SeedSampleData
//	harness remigrate FIXTURE [--rows]  the same, then MigrateDB a second time (the next start)
//	harness fresh                       an empty database through the same boot order
//
// --rows adds the legacy-derived task items and the tracker responses, row by
// row, to the report.
//
// A fixture is loaded statement by statement, and only statements of the
// kinds legacy SQLite files are made of are run (see allowedStatement), on
// one connection whose attached-database limit is 0: a fixture cannot attach
// another file, VACUUM INTO a file, load an extension or create a trigger.
//
// It never opens ~/.classgo, a config.json, a real data folder or the network.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"classgo/internal/database"

	sqlite "modernc.org/sqlite"
	sqlite3lib "modernc.org/sqlite/lib"
)

const usage = "usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME"

func main() {
	// SeedSampleData logs a line; the report is the only output.
	log.SetOutput(io.Discard)
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	verb := args[0]
	switch {
	case verb == "fresh" && len(args) == 1:
		return boot("", false, false)
	case (verb == "upgrade" || verb == "remigrate") && len(args) == 2:
		return boot(args[1], verb == "remigrate", false)
	case (verb == "upgrade" || verb == "remigrate") && len(args) == 3 && args[2] == "--rows":
		return boot(args[1], verb == "remigrate", true)
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
}

// boot loads fixture (none when empty) into a new SQLite file, runs the boot
// order, optionally MigrateDB again, and prints the report.
func boot(fixture string, again, rows bool) int {
	var fixtureSQL string
	if fixture != "" {
		b, err := os.ReadFile(fixture)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: cannot read fixture %s\n", fixture)
			return 1
		}
		fixtureSQL = string(b)
	}

	dir, err := os.MkdirTemp("", "upgrade-migration-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: cannot make a temporary directory")
		return 1
	}
	defer os.RemoveAll(dir)

	db, err := database.OpenDB(filepath.Join(dir, "classgo.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: cannot open the temporary database")
		return 1
	}
	defer db.Close()

	if err := load(db, fixtureSQL); err != nil {
		fmt.Fprintf(os.Stderr, "error: fixture %s does not load: %s\n", fixture, oneLine(err))
		return 1
	}

	var out []string
	var legacyBefore []string
	migrated := true
	if err := database.MigrateDB(db); err != nil {
		migrated = false
		out = append(out, "step 1 MigrateDB: error: "+oneLine(err))
	} else {
		out = append(out, "step 1 MigrateDB: ok")
	}
	// main.go stops (log.Fatal) when MigrateDB fails, so nothing after it runs.
	if migrated {
		database.SeedSampleData(db)
		out = append(out, "step 2 SeedSampleData: ok")
	} else {
		out = append(out, "step 2 SeedSampleData: not run")
	}
	// remigrate: step 3 is the next start, which runs MigrateDB again whether
	// or not the first start got through it.
	if again {
		legacyBefore = legacyItems(db)
		if err := database.MigrateDB(db); err != nil {
			out = append(out, "step 3 MigrateDB: error: "+oneLine(err))
		} else {
			out = append(out, "step 3 MigrateDB: ok")
		}
	}

	for _, t := range []string{"tracker_items", "student_tracker_items", "task_items"} {
		out = append(out, "rows "+t+": "+count(db, t, ""))
	}
	out = append(out, "rows task_items (legacy): "+count(db, "task_items", " WHERE legacy_table IS NOT NULL"))
	for _, t := range []string{"tracker_responses", "users"} {
		out = append(out, "rows "+t+": "+count(db, t, ""))
	}
	out = append(out, "column tracker_responses.due_date: "+present(db,
		`SELECT COUNT(*) FROM pragma_table_info('tracker_responses') WHERE name = 'due_date'`))
	out = append(out, "index idx_tr_due_date: "+present(db,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_tr_due_date'`))

	if rows {
		items := legacyItems(db)
		if len(items) == 0 {
			out = append(out, "legacy item: none")
		}
		out = append(out, items...)
		if again {
			if strings.Join(items, "\n") == strings.Join(legacyBefore, "\n") {
				out = append(out, "legacy items after step 3: same as after step 2")
			} else {
				out = append(out, "legacy items after step 3: differ from after step 2")
			}
		}
		out = append(out, responses(db)...)
	}

	fmt.Println(strings.Join(out, "\n"))
	return 0
}

// load runs the fixture on one connection whose attached-database limit is
// 0, one statement at a time, refusing any statement allowedStatement does
// not accept before anything of it runs.
func load(db *sql.DB, fixtureSQL string) error {
	stmts, err := splitStatements(fixtureSQL)
	if err != nil {
		return err
	}
	for i, st := range stmts {
		if !allowedStatement(st) {
			return fmt.Errorf("statement %d is not allowed: %s", i+1, firstWords(st, 3))
		}
	}
	if len(stmts) == 0 {
		return nil
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := sqlite.Limit(conn, sqlite3lib.SQLITE_LIMIT_ATTACHED, 0); err != nil {
		return err
	}
	for _, st := range stmts {
		if _, err := conn.ExecContext(ctx, st); err != nil {
			return err
		}
	}
	return nil
}

// allowedStatement accepts the statement kinds legacy ClassGo files are made
// of: CREATE TABLE, CREATE [UNIQUE] INDEX, INSERT INTO, BEGIN [TRANSACTION],
// COMMIT, and PRAGMA foreign_keys. Keywords are matched ignoring case. Any
// other statement (ATTACH, VACUUM, CREATE TRIGGER or VIEW, a SELECT, another
// PRAGMA, ...) is refused, and so is any statement that names
// load_extension.
func allowedStatement(st string) bool {
	w := strings.Fields(strings.ToUpper(st))
	if strings.Contains(strings.ToLower(st), "load_extension") {
		return false
	}
	has := func(words ...string) bool {
		if len(w) < len(words) {
			return false
		}
		for i, x := range words {
			if w[i] != x {
				return false
			}
		}
		return true
	}
	switch {
	case has("CREATE", "TABLE"), has("CREATE", "INDEX"), has("CREATE", "UNIQUE", "INDEX"), has("INSERT", "INTO"):
		return true
	case has("BEGIN") && len(w) == 1, has("BEGIN", "TRANSACTION") && len(w) == 2, has("COMMIT") && len(w) == 1:
		return true
	case len(w) >= 1 && strings.HasPrefix(w[0], "PRAGMA") && strings.HasPrefix(strings.Join(w, " "), "PRAGMA FOREIGN_KEYS"):
		return true
	}
	return false
}

// splitStatements splits SQL text at the semicolons that end statements:
// not inside a '...', "...", `...` or [...] quote, a -- comment or a /* */
// comment. Comments are dropped; empty statements are skipped.
func splitStatements(text string) ([]string, error) {
	var stmts []string
	var cur strings.Builder
	flush := func() {
		if st := strings.TrimSpace(cur.String()); st != "" {
			stmts = append(stmts, st)
		}
		cur.Reset()
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '-' && i+1 < len(text) && text[i+1] == '-':
			for i < len(text) && text[i] != '\n' {
				i++
			}
			cur.WriteByte(' ')
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("unterminated comment")
			}
			i += 2 + end + 1
			cur.WriteByte(' ')
		case c == '\'' || c == '"' || c == '`' || c == '[':
			closing := c
			if c == '[' {
				closing = ']'
			}
			j := i + 1
			for {
				k := strings.IndexByte(text[j:], closing)
				if k < 0 {
					return nil, fmt.Errorf("unterminated quote")
				}
				j += k
				// A doubled quote inside '...', "..." or `...` is one quote.
				if closing != ']' && j+1 < len(text) && text[j+1] == closing {
					j += 2
					continue
				}
				break
			}
			cur.WriteString(text[i : j+1])
			i = j
		case c == ';':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return stmts, nil
}

func firstWords(st string, n int) string {
	w := strings.Fields(st)
	if len(w) > n {
		w = w[:n]
	}
	return strings.Join(w, " ")
}

// legacyItems lists the task items that came from a legacy table, ordered by
// that table and its id: "legacy item: TABLE #ID -> task_items #ID scope N
// student S name NAME", S being "-" when the item has no student.
func legacyItems(db *sql.DB) []string {
	rs, err := db.Query(`SELECT legacy_table, legacy_id, id, scope, COALESCE(NULLIF(student_id, ''), '-'), name
		FROM task_items WHERE legacy_table IS NOT NULL ORDER BY legacy_table, legacy_id, id`)
	if err != nil {
		return nil
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var table, student, name string
		var legacyID, id, scope int
		if rs.Scan(&table, &legacyID, &id, &scope, &student, &name) == nil {
			out = append(out, fmt.Sprintf("legacy item: %s #%d -> task_items #%d scope %d student %s name %s", table, legacyID, id, scope, student, name))
		}
	}
	return out
}

// responses lists every tracker response, ordered by id: "response #ID:
// TYPE item ITEM NAME STATUS due_date V is_late V responded_by V", V being
// the value, "null", or "absent" when the column does not exist.
func responses(db *sql.DB) []string {
	cols := map[string]bool{}
	if rs, err := db.Query(`SELECT name FROM pragma_table_info('tracker_responses')`); err == nil {
		for rs.Next() {
			var n string
			if rs.Scan(&n) == nil {
				cols[n] = true
			}
		}
		rs.Close()
	}
	if len(cols) == 0 {
		return []string{"response: table absent"}
	}
	opt := func(c string) string {
		if cols[c] {
			return "COALESCE(CAST(" + c + " AS TEXT), 'null')"
		}
		return "'absent'"
	}
	rs, err := db.Query(`SELECT id, item_type, item_id, item_name, status, ` + opt("due_date") + `, ` + opt("is_late") + `, ` + opt("responded_by") + ` FROM tracker_responses ORDER BY id`)
	if err != nil {
		return []string{"response: error: " + oneLine(err)}
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var id, itemID int
		var typ, name, status, due, late, by string
		if rs.Scan(&id, &typ, &itemID, &name, &status, &due, &late, &by) == nil {
			out = append(out, fmt.Sprintf("response #%d: %s item %d %s %s due_date %s is_late %s responded_by %s", id, typ, itemID, name, status, due, late, by))
		}
	}
	if len(out) == 0 {
		out = append(out, "response: none")
	}
	return out
}

// count prints the row count of table (with an optional WHERE clause), or
// "absent" when the table does not exist.
func count(db *sql.DB, table, where string) string {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil || n == 0 {
		return "absent"
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table + where).Scan(&n); err != nil {
		return "error: " + oneLine(err)
	}
	return fmt.Sprint(n)
}

func present(db *sql.DB, query string) string {
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil || n == 0 {
		return "absent"
	}
	return "present"
}

// oneLine normalizes an error text: whitespace runs (newlines included)
// become one space, and the ends are trimmed.
func oneLine(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}
