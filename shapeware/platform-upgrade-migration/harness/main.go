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
//	harness upgrade FIXTURE    load FIXTURE, then MigrateDB, then SeedSampleData
//	harness remigrate FIXTURE  the same, then MigrateDB a second time (the next start)
//	harness fresh              an empty database through the same boot order
//
// It never opens ~/.classgo, a config.json, a real data folder or the network.
package main

import (
	"database/sql"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"classgo/internal/database"
)

const usage = "usage: migration upgrade FIXTURE | remigrate FIXTURE | fresh | gotest PKG NAME"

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
		return boot("", false)
	case (verb == "upgrade" || verb == "remigrate") && len(args) == 2:
		return boot(args[1], verb == "remigrate")
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
}

// boot loads fixture (none when empty) into a new SQLite file, runs the boot
// order, optionally MigrateDB again, and prints the report.
func boot(fixture string, again bool) int {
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

	if strings.TrimSpace(fixtureSQL) != "" {
		if _, err := db.Exec(fixtureSQL); err != nil {
			fmt.Fprintf(os.Stderr, "error: fixture %s does not load: %s\n", fixture, oneLine(err))
			return 1
		}
	}

	var out []string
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

	fmt.Println(strings.Join(out, "\n"))
	return 0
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
