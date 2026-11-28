package reports_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"classgo/internal/database"
	"classgo/internal/reports"
)

var updateGoldens = flag.Bool("update", false, "update report golden files under testdata/")

const (
	fixtureDailyDate = "2026-02-11" // Wednesday
)

var (
	fixtureWeeklyRange   = reports.DateRange{From: "2026-02-09", To: "2026-02-15"}
	fixtureBiweeklyRange = reports.DateRange{From: "2026-02-02", To: "2026-02-15"}
	fixtureMonthlyRange  = reports.DateRange{From: "2026-02-01", To: "2026-02-28"}
)

// setupReportsFixture creates an isolated SQLite database populated with
// deterministic synthetic roster, schedule, attendance, tracker, audit, and
// time-off records covering every report builder in the catalog.
func setupReportsFixture(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "reports_fixture.db")
	db, err := database.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate fixture db: %v", err)
	}

	stmts := []string{
		// Parents: P001 has email; P002 has empty email (exercises profile gap parents_no_email).
		`INSERT INTO parents (id, first_name, last_name, email, phone, deleted) VALUES
			('P001', 'Parent', 'Alpha', 'p001@example.test', '555-0101', 0),
			('P002', 'Parent', 'Beta', '', '555-0102', 0)`,

		// Teachers: T01 & T02 active; T03 inactive (excluded from active teacher reports).
		`INSERT INTO teachers (id, first_name, last_name, email, phone, subjects, active, deleted) VALUES
			('T01', 'Teacher', 'Alpha', 't01@example.test', '555-0201', 'Math;Science', 1, 0),
			('T02', 'Teacher', 'Beta', 't02@example.test', '555-0202', 'Reading', 1, 0),
			('T03', 'Teacher', 'Gamma', 't03@example.test', '555-0203', 'History', 0, 0)`,

		// Rooms
		`INSERT INTO rooms (id, name, capacity, notes, deleted) VALUES
			('R01', 'Room Alpha', 10, 'Synthetic main room', 0),
			('R02', 'Room Beta', 6, 'Synthetic tutoring room', 0)`,

		// Students:
		// S001 & S002 belong to family P001 (S002 missing DOB).
		// S003 belongs to family P002 (missing grade).
		// S004 has no parent (missing parent; no-show in target week).
		// S005 belongs to P002 but active=0, deleted=0 (pins GetAllActiveStudentIDs vs GetParentStudentIDs).
		// S006 belongs to P001 but deleted=1 (excluded everywhere).
		`INSERT INTO students (id, first_name, last_name, grade, school, parent_id, dob, profile_status, active, deleted) VALUES
			('S001', 'Student', 'One', '10', 'Synthetic High', 'P001', '2010-05-01', 'complete', 1, 0),
			('S002', 'Student', 'Two', '9', 'Synthetic High', 'P001', '', 'pending', 1, 0),
			('S003', 'Student', 'Three', '', 'Synthetic Middle', 'P002', '2012-08-15', 'pending', 1, 0),
			('S004', 'Student', 'Four', '11', 'Synthetic High', '', '2009-03-20', 'complete', 1, 0),
			('S005', 'Student', 'Five', '12', 'Synthetic High', 'P002', '2008-11-10', 'complete', 0, 0),
			('S006', 'Student', 'Six', '10', 'Synthetic High', 'P001', '2010-01-01', 'complete', 0, 1)`,

		// Schedules: T01 teaches S001 & S002 (type 'class'); T02 teaches S003 (type 'tutoring').
		`INSERT INTO schedules (id, day_of_week, start_time, end_time, teacher_id, room_id, subject, student_ids, effective_from, effective_until, type, deleted) VALUES
			('SCH01', 'Monday', '09:00', '11:00', 'T01', 'R01', 'Math', 'S001;S002', '2026-01-01', '2026-12-31', 'class', 0),
			('SCH02', 'Wednesday', '14:00', '16:00', 'T01', 'R01', 'Science', 'S001;S002', '2026-01-01', '2026-12-31', 'class', 0),
			('SCH03', 'Tuesday', '10:00', '11:30', 'T02', 'R02', 'Reading', 'S003', '2026-01-01', '2026-12-31', 'tutoring', 0)`,

		// Student attendance:
		// id=1,9,10 in prior week (incl. 2026-02-04, 7 days before 2026-02-11) for week-over-week delta
		// and 8 total operating days in Feb 2026 (power-of-two denominator avoids float ULP drift across map order).
		// id=2..5: S001 attends 4 days in target week (consistent, 2-day streak at 2026-02-15).
		// id=6: S002 attends 1 day on 2026-02-11 with open session (check_out_time NULL; sporadic & new student).
		// id=7..8: S003 attends 2 days (id=8 intentionally omits attendance_meta to pin parent vs daily behavior).
		`INSERT INTO attendance (id, student_id, student_name, device_type, check_in_time, check_out_time) VALUES
			(1, 'S001', 'Student One', 'kiosk', '2026-02-04 09:00:00', '2026-02-04 11:00:00'),
			(2, 'S001', 'Student One', 'kiosk', '2026-02-09 09:00:00', '2026-02-09 11:00:00'),
			(3, 'S001', 'Student One', 'mobile', '2026-02-11 14:00:00', '2026-02-11 16:00:00'),
			(4, 'S001', 'Student One', 'kiosk', '2026-02-14 10:00:00', '2026-02-14 12:00:00'),
			(5, 'S001', 'Student One', 'kiosk', '2026-02-15 10:00:00', '2026-02-15 11:30:00'),
			(6, 'S002', 'Student Two', 'kiosk', '2026-02-11 14:05:00', NULL),
			(7, 'S003', 'Student Three', 'mobile', '2026-02-10 10:00:00', '2026-02-10 11:30:00'),
			(8, 'S003', 'Student Three', 'mobile', '2026-02-11 10:00:00', '2026-02-11 11:00:00'),
			(9, 'S001', 'Student One', 'kiosk', '2026-02-02 09:00:00', '2026-02-02 11:00:00'),
			(10, 'S001', 'Student One', 'kiosk', '2026-02-05 09:00:00', '2026-02-05 11:00:00')`,

		`INSERT INTO attendance_meta (attendance_id, student_id, schedule_id) VALUES
			(1, 'S001', 'SCH02'),
			(2, 'S001', 'SCH01'),
			(3, 'S001', 'SCH02'),
			(4, 'S001', 'SCH01'),
			(5, 'S001', 'SCH01'),
			(6, 'S002', 'SCH02'),
			(7, 'S003', 'SCH03'),
			(9, 'S001', 'SCH01'),
			(10, 'S001', 'SCH02')`,

		// Teacher attendance on 2026-02-11 (pins merge into DailyAttendanceRecord.Records).
		`INSERT INTO teacher_attendance (id, teacher_id, teacher_name, device_type, check_in_time, check_out_time) VALUES
			(1, 'T01', 'Teacher Alpha', 'kiosk', '2026-02-11 08:45:00', '2026-02-11 16:15:00')`,

		// Task items:
		// id=1: center weekly todo active across Feb 2026.
		// id=2: personal todo for S001 created by T01.
		// id=3: personal todo for S002 created by T01.
		// id=4: upcoming personal task for S001 due 2026-02-18 (within 7 days after 2026-02-15).
		// id=5: upcoming personal task for S003 due 2026-02-19 (must not appear in P001 report).
		`INSERT INTO task_items (id, scope, student_id, type, name, notes, start_date, end_date, priority, recurrence, category, created_by, owner_type, completed, active, deleted, created_at, updated_at) VALUES
			(1, 1, NULL, 'todo', 'Weekly Goal Check', 'Center-wide reflection', '2026-02-01', '2026-02-28', 'medium', 'weekly', 'Reflection', 'admin', 'admin', 0, 1, 0, '2026-02-01 08:00:00', '2026-02-01 08:00:00'),
			(2, 3, 'S001', 'todo', 'Algebra Problem Set', 'Complete odd problems', '2026-02-09', '2026-02-15', 'high', 'none', 'Math', 'T01', 'teacher', 0, 1, 0, '2026-02-10 09:00:00', '2026-02-10 09:00:00'),
			(3, 3, 'S002', 'todo', 'Science Lab Prep', 'Read lab safety sheet', '2026-02-09', '2026-02-15', 'medium', 'none', 'Science', 'T01', 'teacher', 0, 1, 0, '2026-02-11 09:00:00', '2026-02-11 09:00:00'),
			(4, 3, 'S001', 'task', 'Essay Outline', 'Draft three-point thesis', '2026-02-10', '2026-02-18', 'high', 'none', 'Writing', 'T01', 'teacher', 0, 1, 0, '2026-02-10 10:00:00', '2026-02-10 10:00:00'),
			(5, 3, 'S003', 'task', 'Reading Chapter 4', 'Summarize main idea', '2026-02-10', '2026-02-19', 'medium', 'none', 'Reading', 'T02', 'teacher', 0, 1, 0, '2026-02-10 11:00:00', '2026-02-10 11:00:00')`,

		// Tracker responses:
		// S001 completes all items in week Feb 9-15 (one late) and prior week -> distinct completion% from S002 (0%).
		// S002 marks item 3 not_done (late).
		// S003 completes item 1 on 2026-02-10.
		`INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, due_date, is_late) VALUES
			(1, 'S001', 'Student One', 'global', 1, 'Weekly Goal Check', 'done', 'Week 1 goals met', '2026-02-04', 1, '2026-02-04 11:00:00', '2026-02-04', 0),
			(2, 'S001', 'Student One', 'global', 1, 'Weekly Goal Check', 'done', 'Week 2 goals met', '2026-02-09', 2, '2026-02-09 11:00:00', '2026-02-09', 0),
			(3, 'S001', 'Student One', 'personal', 2, 'Algebra Problem Set', 'done', 'Submitted late', '2026-02-11', 3, '2026-02-11 16:00:00', '2026-02-10', 1),
			(4, 'S002', 'Student Two', 'personal', 3, 'Science Lab Prep', 'not_done', 'Left notebook at home', '2026-02-11', 6, '2026-02-11 15:00:00', '2026-02-10', 1),
			(5, 'S003', 'Student Three', 'global', 1, 'Weekly Goal Check', 'done', 'Completed reading goal', '2026-02-10', 7, '2026-02-10 11:30:00', '2026-02-10', 0)`,

		// Check-in audit flags:
		// Two flags for S002 in target week (repeat offender), plus one historical flag in Jan 2026
		// (pins GetFlaggedAudits WHERE clause returning all flagged rows regardless of date filter).
		`INSERT INTO checkin_audit (id, attendance_id, student_name, student_id, device_type, client_ip, fingerprint, device_id, action, created_at, flagged, flag_reason) VALUES
			(1, 6, 'Student Two', 'S002', 'mobile', '10.0.0.50', 'fp-alpha', 'dev-1', 'checkin', '2026-02-10 14:00:00', 1, 'Same device checked in multiple students within 5 minutes'),
			(2, 6, 'Student Two', 'S002', 'mobile', '10.0.0.50', 'fp-alpha', 'dev-1', 'checkin', '2026-02-11 14:05:00', 1, 'Same device checked in 3+ different students today'),
			(3, 1, 'Student One', 'S001', 'mobile', '10.0.0.99', 'fp-beta', 'dev-2', 'checkin', '2026-01-15 09:00:00', 1, 'Same device checked in multiple students within 5 minutes'),
			(4, 2, 'Student One', 'S001', 'kiosk', '10.0.0.10', '', '', 'checkin', '2026-02-09 09:00:00', 0, '')`,

		// Staff time off: T01 takes 1h sick leave on Wednesday 2026-02-11 against 'class' schedule.
		`INSERT INTO timeoff (id, user_id, user_type, date, type, schedule_type, hours, notes, created_by, created_at) VALUES
			(1, 'T01', 'teacher', '2026-02-11', 'sick', 'class', 1.0, 'Synthetic appointment', 'admin', '2026-02-01 08:00:00')`,
	}

	for i, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed statement #%d failed: %v\nSQL: %s", i+1, err, stmt)
		}
	}

	return db
}

// describeJSONShape recursively extracts the structural type signature of any
// unmarshaled JSON value (keys and value kinds: object, array, string, number,
// bool, null) so tests explicitly pin JSON shape in addition to golden bytes.
func describeJSONShape(v any) any {
	switch val := v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		if len(val) == 0 {
			return []any{}
		}
		return []any{describeJSONShape(val[0])}
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, child := range val {
			out[k] = describeJSONShape(child)
		}
		return out
	default:
		return fmt.Sprintf("%T", v)
	}
}

func assertGoldenJSON(t *testing.T, goldenName string, gotValue any) {
	t.Helper()

	gotBytes, err := json.MarshalIndent(gotValue, "", "  ")
	if err != nil {
		t.Fatalf("marshal %s: %v", goldenName, err)
	}
	gotBytes = append(gotBytes, '\n')

	goldenPath := filepath.Join("testdata", goldenName+".golden.json")
	if *updateGoldens {
		if err := os.MkdirAll("testdata", 0755); err != nil {
			t.Fatalf("mkdir testdata: %v", err)
		}
		if err := os.WriteFile(goldenPath, gotBytes, 0644); err != nil {
			t.Fatalf("write golden %s: %v", goldenPath, err)
		}
	}

	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden %s: %v", goldenPath, err)
	}

	var gotAny, wantAny any
	if err := json.Unmarshal(gotBytes, &gotAny); err != nil {
		t.Fatalf("unmarshal got JSON for %s: %v", goldenName, err)
	}
	if err := json.Unmarshal(wantBytes, &wantAny); err != nil {
		t.Fatalf("unmarshal golden JSON for %s: %v", goldenName, err)
	}

	gotShape := describeJSONShape(gotAny)
	wantShape := describeJSONShape(wantAny)
	if !reflect.DeepEqual(gotShape, wantShape) {
		gotShapeJSON, _ := json.MarshalIndent(gotShape, "", "  ")
		wantShapeJSON, _ := json.MarshalIndent(wantShape, "", "  ")
		t.Errorf("JSON shape mismatch for %s:\ngot shape:\n%s\nwant shape:\n%s", goldenName, gotShapeJSON, wantShapeJSON)
	}

	normWant := bytes.ReplaceAll(wantBytes, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(gotBytes, normWant) {
		t.Errorf("golden mismatch for %s:\ngot:\n%s\nwant:\n%s", goldenName, gotBytes, normWant)
	}
}

func TestAllCatalogBuilders_GoldenAndShape(t *testing.T) {
	db := setupReportsFixture(t)

	catalog := reports.AllReports()
	assertGoldenJSON(t, "catalog", catalog)

	builders := map[string]func() (any, error){
		reports.ReportAdminDailyAttendance: func() (any, error) {
			return reports.DailyAttendanceRecord(db, fixtureDailyDate)
		},
		reports.ReportAdminWeeklyPerf: func() (any, error) {
			return reports.WeeklyCenterPerformance(db, fixtureWeeklyRange)
		},
		reports.ReportAdminTeacherWorkload: func() (any, error) {
			return reports.TeacherWorkloadReport(db, fixtureWeeklyRange)
		},
		reports.ReportAdminMonthlyDash: func() (any, error) {
			return reports.MonthlyDashboard(db, fixtureMonthlyRange)
		},
		reports.ReportAdminEngagement: func() (any, error) {
			return reports.EngagementScorecard(db, fixtureWeeklyRange)
		},
		reports.ReportAdminAudit: func() (any, error) {
			return reports.AuditComplianceLog(db, fixtureWeeklyRange)
		},
		reports.ReportTeacherWeeklyHours: func() (any, error) {
			return reports.WeeklyHoursActivity(db, fixtureWeeklyRange, "T01")
		},
		reports.ReportTeacherBiweekly: func() (any, error) {
			return reports.BiweeklyStudentSummary(db, fixtureBiweeklyRange, "T01")
		},
		reports.ReportTeacherMonthlySummary: func() (any, error) {
			return reports.MonthlyTeachingSummary(db, fixtureMonthlyRange, "T01")
		},
		reports.ReportParentChildActivity: func() (any, error) {
			return reports.ChildAttendanceProgress(db, fixtureWeeklyRange, "P001")
		},
		reports.ReportStudentWeekly: func() (any, error) {
			return reports.MyWeeklySummary(db, fixtureWeeklyRange, "S001")
		},
		reports.ReportStudentMonthly: func() (any, error) {
			return reports.MyMonthlyProgress(db, fixtureMonthlyRange, "S001")
		},
		reports.ReportAdminStaffTimesheet: func() (any, error) {
			return reports.AdminStaffTimesheet(db, fixtureWeeklyRange)
		},
		reports.ReportTeacherTimesheet: func() (any, error) {
			return reports.StaffTimesheet(db, fixtureWeeklyRange, "T01")
		},
	}

	// Ensure every report in AllReports() has a characterization builder entry.
	for _, def := range catalog {
		if _, ok := builders[def.Type]; !ok {
			t.Fatalf("catalog report %q (%s) has no characterization test builder", def.Type, def.Name)
		}
	}
	if len(builders) != len(catalog) {
		t.Fatalf("builder map has %d entries, catalog has %d", len(builders), len(catalog))
	}

	for _, def := range catalog {
		def := def
		t.Run(def.Type, func(t *testing.T) {
			got, err := builders[def.Type]()
			if err != nil {
				t.Fatalf("builder %s returned error: %v", def.Type, err)
			}
			assertGoldenJSON(t, def.Type, got)
		})
	}
}

func TestRoleScoping_CatalogByRole(t *testing.T) {
	cases := []struct {
		role string
		want []string
	}{
		{
			role: "admin",
			want: []string{
				reports.ReportAdminDailyAttendance,
				reports.ReportAdminWeeklyPerf,
				reports.ReportAdminTeacherWorkload,
				reports.ReportAdminMonthlyDash,
				reports.ReportAdminEngagement,
				reports.ReportAdminAudit,
				reports.ReportAdminStaffTimesheet,
			},
		},
		{
			// Empty user_type defaults to admin in ReportsForRole.
			role: "",
			want: []string{
				reports.ReportAdminDailyAttendance,
				reports.ReportAdminWeeklyPerf,
				reports.ReportAdminTeacherWorkload,
				reports.ReportAdminMonthlyDash,
				reports.ReportAdminEngagement,
				reports.ReportAdminAudit,
				reports.ReportAdminStaffTimesheet,
			},
		},
		{
			role: "teacher",
			want: []string{
				reports.ReportTeacherWeeklyHours,
				reports.ReportTeacherBiweekly,
				reports.ReportTeacherMonthlySummary,
				reports.ReportTeacherTimesheet,
			},
		},
		{
			role: "parent",
			want: []string{reports.ReportParentChildActivity},
		},
		{
			role: "student",
			want: []string{
				reports.ReportStudentWeekly,
				reports.ReportStudentMonthly,
			},
		},
		{
			role: "unknown-role",
			want: nil,
		},
	}

	for _, tc := range cases {
		gotDefs := reports.ReportsForRole(tc.role)
		var got []string
		for _, d := range gotDefs {
			got = append(got, d.Type)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ReportsForRole(%q) = %v, want %v", tc.role, got, tc.want)
		}
	}
}

func TestRoleScoping_ParentCannotReadAnotherFamilysChild(t *testing.T) {
	db := setupReportsFixture(t)

	// Family P001 owns active children S001 and S002 (S006 is deleted; S003 belongs to P002; S004 has no parent).
	p1, err := reports.ChildAttendanceProgress(db, fixtureWeeklyRange, "P001")
	if err != nil {
		t.Fatalf("ChildAttendanceProgress(P001): %v", err)
	}
	var p1IDs []string
	for _, c := range p1.Children {
		p1IDs = append(p1IDs, c.StudentID)
		for _, task := range c.UpcomingTasks {
			if task.Name == "Reading Chapter 4" {
				t.Errorf("P001 child %s leaked S003 personal upcoming task %q", c.StudentID, task.Name)
			}
		}
	}
	if !reflect.DeepEqual(p1IDs, []string{"S001", "S002"}) {
		t.Errorf("P001 children = %v, want [S001 S002]", p1IDs)
	}

	// Family P002 owns active child S003 (S005 is inactive; P001's children S001/S002 must not appear).
	p2, err := reports.ChildAttendanceProgress(db, fixtureWeeklyRange, "P002")
	if err != nil {
		t.Fatalf("ChildAttendanceProgress(P002): %v", err)
	}
	var p2IDs []string
	for _, c := range p2.Children {
		p2IDs = append(p2IDs, c.StudentID)
		for _, task := range c.UpcomingTasks {
			if task.Name == "Essay Outline" {
				t.Errorf("P002 child %s leaked S001 personal upcoming task %q", c.StudentID, task.Name)
			}
		}
	}
	if !reflect.DeepEqual(p2IDs, []string{"S003"}) {
		t.Errorf("P002 children = %v, want [S003]", p2IDs)
	}
	// Pins current behavior: S003 has 2 attendance rows in target week (id=7 with attendance_meta,
	// id=8 without attendance_meta), and ChildAttendanceProgress queries AttendeesByDateRange
	// which joins attendance_meta on am.student_id = ?, returning only id=7 (1 day).
	if len(p2.Children) == 1 && p2.Children[0].DaysAttended != 1 {
		t.Errorf("P002 S003 DaysAttended = %d, want 1 (pinned attendance_meta join behavior)", p2.Children[0].DaysAttended)
	}

	// Non-existent or childless parent gets empty children list.
	pNone, err := reports.ChildAttendanceProgress(db, fixtureWeeklyRange, "P999")
	if err != nil {
		t.Fatalf("ChildAttendanceProgress(P999): %v", err)
	}
	if len(pNone.Children) != 0 {
		t.Errorf("P999 children = %v, want empty", pNone.Children)
	}
}

func TestRoleScoping_TeacherSeesOnlyOwnStudents(t *testing.T) {
	db := setupReportsFixture(t)

	// T01 teaches SCH01 & SCH02 with enrolled students S001, S002 (never T02's S003 or unenrolled S004).
	t1Weekly, err := reports.WeeklyHoursActivity(db, fixtureWeeklyRange, "T01")
	if err != nil {
		t.Fatalf("WeeklyHoursActivity(T01): %v", err)
	}
	for _, c := range t1Weekly.Classes {
		if c.ScheduleID != "SCH01" && c.ScheduleID != "SCH02" {
			t.Errorf("T01 weekly classes leaked schedule %s", c.ScheduleID)
		}
	}
	if t1Weekly.UniqueStudents != 2 {
		t.Errorf("T01 UniqueStudents = %d, want 2", t1Weekly.UniqueStudents)
	}

	t1Biweekly, err := reports.BiweeklyStudentSummary(db, fixtureBiweeklyRange, "T01")
	if err != nil {
		t.Fatalf("BiweeklyStudentSummary(T01): %v", err)
	}
	var t1StudentIDs []string
	for _, s := range t1Biweekly.Students {
		t1StudentIDs = append(t1StudentIDs, s.StudentID)
	}
	sort.Strings(t1StudentIDs)
	if !reflect.DeepEqual(t1StudentIDs, []string{"S001", "S002"}) {
		t.Errorf("T01 biweekly students = %v, want [S001 S002]", t1StudentIDs)
	}

	t1Monthly, err := reports.MonthlyTeachingSummary(db, fixtureMonthlyRange, "T01")
	if err != nil {
		t.Fatalf("MonthlyTeachingSummary(T01): %v", err)
	}
	var t1MonthlyIDs []string
	for _, s := range t1Monthly.Students {
		t1MonthlyIDs = append(t1MonthlyIDs, s.StudentID)
	}
	sort.Strings(t1MonthlyIDs)
	if !reflect.DeepEqual(t1MonthlyIDs, []string{"S001", "S002"}) {
		t.Errorf("T01 monthly students = %v, want [S001 S002]", t1MonthlyIDs)
	}

	// T02 teaches SCH03 with only S003 enrolled, and has no time-off entries.
	t2Weekly, err := reports.WeeklyHoursActivity(db, fixtureWeeklyRange, "T02")
	if err != nil {
		t.Fatalf("WeeklyHoursActivity(T02): %v", err)
	}
	if len(t2Weekly.Classes) != 1 || t2Weekly.Classes[0].ScheduleID != "SCH03" {
		t.Errorf("T02 weekly classes = %+v, want [SCH03]", t2Weekly.Classes)
	}
	t2Biweekly, err := reports.BiweeklyStudentSummary(db, fixtureBiweeklyRange, "T02")
	if err != nil {
		t.Fatalf("BiweeklyStudentSummary(T02): %v", err)
	}
	if len(t2Biweekly.Students) != 1 || t2Biweekly.Students[0].StudentID != "S003" {
		t.Errorf("T02 biweekly students = %+v, want [S003]", t2Biweekly.Students)
	}
	t2Timesheet, err := reports.StaffTimesheet(db, fixtureWeeklyRange, "T02")
	if err != nil {
		t.Fatalf("StaffTimesheet(T02): %v", err)
	}
	if t2Timesheet.TotalScheduled != 1.5 || t2Timesheet.TotalTimeOff != 0 || t2Timesheet.NetHours != 1.5 {
		t.Errorf("T02 timesheet totals = scheduled %.1f / timeoff %.1f / net %.1f, want 1.5 / 0 / 1.5",
			t2Timesheet.TotalScheduled, t2Timesheet.TotalTimeOff, t2Timesheet.NetHours)
	}
}

func TestRoleScoping_StudentSeesOnlySelf(t *testing.T) {
	db := setupReportsFixture(t)

	s1Weekly, err := reports.MyWeeklySummary(db, fixtureWeeklyRange, "S001")
	if err != nil {
		t.Fatalf("MyWeeklySummary(S001): %v", err)
	}
	s2Weekly, err := reports.MyWeeklySummary(db, fixtureWeeklyRange, "S002")
	if err != nil {
		t.Fatalf("MyWeeklySummary(S002): %v", err)
	}
	s3Weekly, err := reports.MyWeeklySummary(db, fixtureWeeklyRange, "S003")
	if err != nil {
		t.Fatalf("MyWeeklySummary(S003): %v", err)
	}

	if s1Weekly.StudentID != "S001" || s1Weekly.StudentName != "Student One" || s1Weekly.DaysAttended != 4 || s1Weekly.TasksCompleted != 2 {
		t.Errorf("unexpected S001 weekly summary: %+v", s1Weekly)
	}
	if s2Weekly.StudentID != "S002" || s2Weekly.StudentName != "Student Two" || s2Weekly.DaysAttended != 1 || s2Weekly.TasksCompleted != 0 {
		t.Errorf("unexpected S002 weekly summary: %+v", s2Weekly)
	}
	// S003 has no personal todo in week Feb 9-15, only the 1 center todo (which S003 completed).
	if s3Weekly.StudentID != "S003" || s3Weekly.TasksTotal != 1 || s3Weekly.TasksCompleted != 1 || s3Weekly.LateCount != 0 {
		t.Errorf("unexpected S003 weekly summary (personal items from S001/S002 must not leak): %+v", s3Weekly)
	}

	s3Monthly, err := reports.MyMonthlyProgress(db, fixtureMonthlyRange, "S003")
	if err != nil {
		t.Fatalf("MyMonthlyProgress(S003): %v", err)
	}
	if len(s3Monthly.CategoryBreakdown) != 1 || s3Monthly.CategoryBreakdown[0].Category != "Reflection" {
		t.Errorf("S003 category breakdown = %+v, want only Reflection", s3Monthly.CategoryBreakdown)
	}
}

func TestSubscriptions_CRUDAndUserScoping(t *testing.T) {
	db := setupReportsFixture(t)

	id1, err := reports.CreateSubscription(db, reports.ReportSubscription{
		UserID:     "P001",
		UserType:   "parent",
		ReportType: reports.ReportParentChildActivity,
		Frequency:  "weekly",
		DayOfWeek:  "friday",
		Channel:    "email",
	})
	if err != nil {
		t.Fatalf("CreateSubscription P001: %v", err)
	}
	_, err = reports.CreateSubscription(db, reports.ReportSubscription{
		UserID:     "P002",
		UserType:   "parent",
		ReportType: reports.ReportParentChildActivity,
		Frequency:  "monthly",
		DayOfWeek:  "monday",
		Channel:    "email",
	})
	if err != nil {
		t.Fatalf("CreateSubscription P002: %v", err)
	}

	p1Subs, err := reports.GetSubscriptions(db, "P001", "parent")
	if err != nil {
		t.Fatalf("GetSubscriptions(P001): %v", err)
	}
	if len(p1Subs) != 1 || p1Subs[0].UserID != "P001" {
		t.Fatalf("P001 subscriptions = %+v, want 1 row for P001", p1Subs)
	}

	// DeleteSubscription scopes by (id, user_id, user_type): P002 cannot delete P001's subscription.
	if err := reports.DeleteSubscription(db, int(id1), "P002", "parent"); err != nil {
		t.Fatalf("DeleteSubscription cross-user call: %v", err)
	}
	p1SubsAfter, _ := reports.GetSubscriptions(db, "P001", "parent")
	if len(p1SubsAfter) != 1 {
		t.Errorf("cross-user DeleteSubscription removed P001 subscription; remaining=%d", len(p1SubsAfter))
	}

	// UpdateSubscription updates frequency/active by ID.
	if err := reports.UpdateSubscription(db, int(id1), "biweekly", "friday", "email", false); err != nil {
		t.Fatalf("UpdateSubscription: %v", err)
	}
	active, err := reports.GetActiveSubscriptions(db)
	if err != nil {
		t.Fatalf("GetActiveSubscriptions: %v", err)
	}
	if len(active) != 1 || active[0].UserID != "P002" {
		t.Errorf("GetActiveSubscriptions = %+v, want only active P002 subscription", active)
	}
}

func TestDateRangeHelpers_AndScheduledArchivers(t *testing.T) {
	// Sunday 2026-02-15 belongs to ISO week Mon 2026-02-09 .. Sun 2026-02-15.
	sun := time.Date(2026, 2, 15, 12, 0, 0, 0, time.Local)
	if got := reports.WeekRange(sun); got != (reports.DateRange{From: "2026-02-09", To: "2026-02-15"}) {
		t.Errorf("WeekRange(Sunday) = %+v, want 2026-02-09..2026-02-15", got)
	}
	if got := reports.MonthRange(sun); got != (reports.DateRange{From: "2026-02-01", To: "2026-02-28"}) {
		t.Errorf("MonthRange(Feb 2026) = %+v, want 2026-02-01..2026-02-28", got)
	}
	if got := reports.BiweeklyRange(sun); got != (reports.DateRange{From: "2026-02-02", To: "2026-02-15"}) {
		t.Errorf("BiweeklyRange(2026-02-15) = %+v, want 2026-02-02..2026-02-15", got)
	}

	// Exercise XLSX archive writers via Run* and ProcessSubscriptions in TempDir.
	db := setupReportsFixture(t)
	reportDir := t.TempDir()

	// Create weekly subscriptions with empty day_of_week so isDue matches any weekday.
	for _, sub := range []reports.ReportSubscription{
		{UserID: "P001", UserType: "parent", ReportType: reports.ReportParentChildActivity, Frequency: "weekly", DayOfWeek: "", Channel: "email"},
		{UserID: "T01", UserType: "teacher", ReportType: reports.ReportTeacherTimesheet, Frequency: "weekly", DayOfWeek: "", Channel: "email"},
		{UserID: "admin", UserType: "admin", ReportType: reports.ReportAdminStaffTimesheet, Frequency: "weekly", DayOfWeek: "", Channel: "email"},
	} {
		if _, err := reports.CreateSubscription(db, sub); err != nil {
			t.Fatalf("CreateSubscription(%s): %v", sub.ReportType, err)
		}
	}

	reports.RunDailyAttendance(db, reportDir)
	reports.RunWeeklyAudit(db, reportDir)
	reports.RunMonthlyDashboard(db, reportDir)
	reports.ProcessSubscriptions(db, reportDir)

	for _, subdir := range []string{"admin", "parent", "teacher"} {
		entries, err := os.ReadDir(filepath.Join(reportDir, subdir))
		if err != nil {
			t.Fatalf("read %s archive dir: %v", subdir, err)
		}
		if len(entries) == 0 {
			t.Errorf("expected archived XLSX files in %s, found none", subdir)
		}
	}
}
