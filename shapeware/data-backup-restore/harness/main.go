// Command harness drives ClassGo's backup export and restore for the
// data-backup-restore shapeware surface. It is surface tooling, not part of
// ClassGo: the classgo binary never contains it, and it only ever opens
// SQLite files it creates under a fresh temporary folder.
//
// Usage:
//
//	harness roundtrip FIXTURE
//
// roundtrip makes a source database (database.OpenDB + database.MigrateDB),
// runs the fixture's source part on it, backs it up with backup.Run into a
// temporary backup folder, makes a second, empty migrated database (the
// target), runs the fixture's target part on it, restores the backup into it
// with backup.Restore, and prints what came back. CONTRACT.md ("Commands",
// "Output rules") is the specification of the output.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"classgo/internal/backup"
	"classgo/internal/database"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// targetMarker is the fixture line that starts the target part.
const targetMarker = "-- @target"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func usage() int {
	fmt.Fprintln(os.Stderr, "usage: harness roundtrip FIXTURE")
	return 2
}

func run(args []string, out io.Writer) int {
	if len(args) != 2 || args[0] != "roundtrip" {
		return usage()
	}
	// The report is held back until the round trip has finished, so an
	// error is the only line a failed run prints.
	var report bytes.Buffer
	if err := roundtrip(args[1], &report); err != nil {
		fmt.Fprintf(out, "error: %v\n", err)
		return 1
	}
	_, _ = out.Write(report.Bytes())
	return 0
}

// splitFixture returns the SQL before and after the target marker line.
func splitFixture(text string) (source, target string) {
	var src, tgt strings.Builder
	cur := &src
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.TrimRight(line, "\r\n") == targetMarker {
			cur = &tgt
			continue
		}
		cur.WriteString(line)
	}
	return src.String(), tgt.String()
}

// checkFixture splits one fixture part into statements and refuses it
// unless every statement is an INSERT. A fixture may only add rows to the
// tables ClassGo's schema already has, so it can never open, attach or
// write another database file (ATTACH, VACUUM INTO, PRAGMA and the rest are
// refused before anything runs).
func checkFixture(text string) ([]string, error) {
	stmts, err := splitStatements(text)
	if err != nil {
		return nil, err
	}
	for i, st := range stmts {
		if kw := firstKeyword(st); kw != "INSERT" {
			return nil, fmt.Errorf("statement %d is not an INSERT (%s)", i+1, kw)
		}
	}
	return stmts, nil
}

// runFixture runs checked statements on db one at a time, on a connection
// that may attach no database at all (SQLITE_LIMIT_ATTACHED 0), as a second
// line of defence; SQLite's load_extension() is off on every connection.
func runFixture(db *sql.DB, stmts []string) error {
	if len(stmts) == 0 {
		return nil
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 0); err != nil {
		return fmt.Errorf("limit attached databases: %w", err)
	}
	if n, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, -1); err != nil || n != 0 {
		return fmt.Errorf("limit attached databases: still %d (%v)", n, err)
	}
	for _, st := range stmts {
		if _, err := conn.ExecContext(ctx, st); err != nil {
			return err
		}
	}
	return nil
}

// splitStatements cuts SQL text at each ";" that is outside a quoted string
// or identifier ('...', "...", `...`, [...]) and outside a comment (-- to
// the end of the line, /* ... */). Comments are dropped; empty statements
// are left out. Unterminated quotes or comments are an error.
func splitStatements(text string) ([]string, error) {
	var out []string
	var cur strings.Builder
	flush := func() {
		if st := strings.TrimSpace(cur.String()); st != "" {
			out = append(out, st)
		}
		cur.Reset()
	}
	r := []rune(text)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '-' && i+1 < len(r) && r[i+1] == '-':
			for i < len(r) && r[i] != '\n' {
				i++
			}
			cur.WriteRune(' ')
		case c == '/' && i+1 < len(r) && r[i+1] == '*':
			j := i + 2
			for j+1 < len(r) && !(r[j] == '*' && r[j+1] == '/') {
				j++
			}
			if j+1 >= len(r) {
				return nil, errors.New("unterminated /* comment")
			}
			i = j + 1
			cur.WriteRune(' ')
		case c == '\'' || c == '"' || c == '`' || c == '[':
			closer := c
			if c == '[' {
				closer = ']'
			}
			cur.WriteRune(c)
			j := i + 1
			for ; j < len(r); j++ {
				cur.WriteRune(r[j])
				if r[j] == closer {
					// A doubled quote inside a string is one quote.
					if closer != ']' && j+1 < len(r) && r[j+1] == closer {
						j++
						cur.WriteRune(r[j])
						continue
					}
					break
				}
			}
			if j >= len(r) {
				return nil, fmt.Errorf("unterminated %c", c)
			}
			i = j
		case c == ';':
			flush()
		default:
			cur.WriteRune(c)
		}
	}
	flush()
	return out, nil
}

// firstKeyword is the run of letters, digits and underscores the statement
// starts with, upper-cased; "" when it starts with anything else.
func firstKeyword(st string) string {
	n := 0
	for n < len(st) {
		b := st[n]
		if b == '_' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' {
			n++
			continue
		}
		break
	}
	return strings.ToUpper(st[:n])
}

func openMigrated(path string) (*sql.DB, error) {
	db, err := database.OpenDB(path)
	if err != nil {
		return nil, err
	}
	if err := database.MigrateDB(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func roundtrip(fixture string, out io.Writer) error {
	raw, err := os.ReadFile(fixture)
	if err != nil {
		return fmt.Errorf("read fixture: %w", err)
	}
	srcSQL, tgtSQL := splitFixture(string(raw))
	// Both parts are checked before anything is made or run.
	srcStmts, err := checkFixture(srcSQL)
	if err != nil {
		return fmt.Errorf("fixture source part: %w", err)
	}
	tgtStmts, err := checkFixture(tgtSQL)
	if err != nil {
		return fmt.Errorf("fixture target part: %w", err)
	}

	tmp, err := os.MkdirTemp("", "backup-harness-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	// The backup package logs through the standard logger; keep its lines
	// (without time stamps) to report the "restored N rows" claims.
	var logs bytes.Buffer
	log.SetFlags(0)
	log.SetOutput(&logs)

	src, err := openMigrated(filepath.Join(tmp, "source.db"))
	if err != nil {
		return fmt.Errorf("source database: %w", err)
	}
	defer src.Close()
	if err := runFixture(src, srcStmts); err != nil {
		return fmt.Errorf("fixture source part: %w", err)
	}

	backupDir := filepath.Join(tmp, "backups")
	zipPath, err := backup.Run(backupDir, map[string]*sql.DB{"classgo": src})
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	entries, rows, err := zipStats(zipPath)
	if err != nil {
		return fmt.Errorf("read backup: %w", err)
	}
	fmt.Fprintf(out, "backup: entries=%d rows=%d\n", entries, rows)

	dst, err := openMigrated(filepath.Join(tmp, "target.db"))
	if err != nil {
		return fmt.Errorf("target database: %w", err)
	}
	defer dst.Close()
	if err := runFixture(dst, tgtStmts); err != nil {
		return fmt.Errorf("fixture target part: %w", err)
	}

	tables, err := userTables(src)
	if err != nil {
		return err
	}
	type count struct{ source, target int }
	counts := map[string]count{}
	before := map[string]map[string][]string{}
	for _, t := range tables {
		s, err := snapshot(src, t)
		if err != nil {
			return err
		}
		d, err := snapshot(dst, t)
		if err != nil {
			return err
		}
		counts[t] = count{rowsIn(s), rowsIn(d)}
		before[t] = s
	}

	used, restored, rerr := backup.Restore(backupDir, map[string]*sql.DB{"classgo": dst})
	status := "none"
	if rerr != nil {
		status = rerr.Error()
	}
	if used != zipPath {
		status = fmt.Sprintf("%s (restored from another file)", status)
	}
	fmt.Fprintf(out, "restore: tables=%d error=%s\n", restored, status)
	for _, line := range strings.Split(logs.String(), "\n") {
		if strings.HasPrefix(line, "Backup: restored ") {
			fmt.Fprintf(out, "log: %s\n", strings.TrimPrefix(line, "Backup: "))
		}
	}

	missing, changed := 0, 0
	var details []string
	for _, t := range tables {
		c := counts[t]
		if c.source == 0 && c.target == 0 {
			continue
		}
		after, err := snapshot(dst, t)
		if err != nil {
			return err
		}
		mode := "filled"
		if c.target > 0 {
			mode = "skipped"
		}
		fmt.Fprintf(out, "table %s source=%d target=%d after=%d %s\n", t, c.source, c.target, rowsIn(after), mode)
		if mode == "skipped" {
			continue
		}
		for _, key := range sortedKeys(before[t]) {
			got, ok := after[key]
			switch {
			case !ok:
				missing++
				details = append(details, fmt.Sprintf("missing %s %s", t, key))
			case !equal(got, before[t][key]):
				changed++
				details = append(details, fmt.Sprintf("changed %s %s", t, key))
			}
		}
	}
	for _, d := range details {
		fmt.Fprintln(out, d)
	}
	if missing == 0 && changed == 0 {
		fmt.Fprintln(out, "result: complete")
	} else {
		fmt.Fprintf(out, "result: lossy (%d missing, %d changed)\n", missing, changed)
	}
	return nil
}

// zipStats counts the CSV entries of a backup and their data rows.
func zipStats(path string) (entries, rows int, err error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return 0, 0, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".csv") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return 0, 0, err
		}
		recs, err := csv.NewReader(rc).ReadAll()
		rc.Close()
		if err != nil {
			return 0, 0, err
		}
		entries++
		if len(recs) > 1 {
			rows += len(recs) - 1
		}
	}
	return entries, rows, nil
}

func userTables(db *sql.DB) ([]string, error) {
	rs, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var n string
		if err := rs.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rs.Err()
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// primaryKey returns the table's primary key columns in key order, or nil.
func primaryKey(db *sql.DB, table string) ([]string, error) {
	rs, err := db.Query("PRAGMA table_info(" + quote(table) + ")")
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	type col struct {
		name string
		pk   int
	}
	var pks []col
	for rs.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rs.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		if pk > 0 {
			pks = append(pks, col{name, pk})
		}
	}
	sort.Slice(pks, func(i, j int) bool { return pks[i].pk < pks[j].pk })
	var names []string
	for _, c := range pks {
		names = append(names, c.name)
	}
	return names, rs.Err()
}

// snapshot maps each row's key to its values. The key is the primary key
// values joined by "|"; a table without one is keyed by all its values, with
// "#n" appended for the n-th duplicate. NULL reads as <NULL>.
func snapshot(db *sql.DB, table string) (map[string][]string, error) {
	pk, err := primaryKey(db, table)
	if err != nil {
		return nil, err
	}
	rs, err := db.Query("SELECT * FROM " + quote(table))
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, c := range cols {
		idx[c] = i
	}
	out := map[string][]string{}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rs.Next() {
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		rec := make([]string, len(cols))
		for i, v := range vals {
			switch x := v.(type) {
			case nil:
				rec[i] = "<NULL>"
			case []byte:
				rec[i] = string(x)
			default:
				rec[i] = fmt.Sprint(x)
			}
		}
		var key string
		if len(pk) > 0 {
			parts := make([]string, len(pk))
			for i, c := range pk {
				parts[i] = rec[idx[c]]
			}
			key = strings.Join(parts, "|")
		} else {
			key = strings.Join(rec, "|")
			base := key
			for n := 2; ; n++ {
				if _, dup := out[key]; !dup {
					break
				}
				key = fmt.Sprintf("%s#%d", base, n)
			}
		}
		out[key] = rec
	}
	if err := rs.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("read %s", table), err)
	}
	return out, nil
}

func rowsIn(m map[string][]string) int { return len(m) }

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
