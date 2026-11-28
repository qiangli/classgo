-- A ClassGo install from before the schema migrations (synthetic data only).
-- The B2 case: one legacy global tracker item and one legacy per-student
-- item, which the upgrade should carry into task_items. Mirrors
-- legacyfixture.CreateOldSchemaClassGoDB(path, true) in
-- internal/database/testdata/legacyfixture: sign_in_time/sign_out_time on
-- attendance, 'adhoc' item_type on tracker_responses, due_date on the tracker
-- tables, a 2-column key on user_preferences, and no users or task_items table.
CREATE TABLE attendance (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	student_name  TEXT NOT NULL,
	device_type   TEXT NOT NULL CHECK(device_type IN ('mobile','kiosk')),
	sign_in_time  DATETIME DEFAULT (datetime('now','localtime')),
	sign_out_time DATETIME
);
CREATE INDEX idx_attendance_date ON attendance(date(sign_in_time));

CREATE TABLE students (
	id         TEXT PRIMARY KEY,
	first_name TEXT NOT NULL,
	last_name  TEXT NOT NULL,
	grade      TEXT,
	school     TEXT,
	parent_id  TEXT,
	notes      TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	row_hash   TEXT
);

CREATE TABLE parents (
	id         TEXT PRIMARY KEY,
	first_name TEXT NOT NULL,
	last_name  TEXT NOT NULL,
	email      TEXT,
	phone      TEXT,
	notes      TEXT,
	row_hash   TEXT
);

CREATE TABLE teachers (
	id         TEXT PRIMARY KEY,
	first_name TEXT NOT NULL,
	last_name  TEXT NOT NULL,
	email      TEXT,
	phone      TEXT,
	subjects   TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	row_hash   TEXT
);

CREATE TABLE rooms (
	id       TEXT PRIMARY KEY,
	name     TEXT NOT NULL,
	capacity INTEGER,
	notes    TEXT,
	row_hash TEXT
);

CREATE TABLE schedules (
	id              TEXT PRIMARY KEY,
	day_of_week     TEXT NOT NULL,
	start_time      TEXT NOT NULL,
	end_time        TEXT NOT NULL,
	teacher_id      TEXT,
	room_id         TEXT,
	subject         TEXT,
	student_ids     TEXT,
	effective_from  TEXT,
	effective_until TEXT,
	row_hash        TEXT
);

CREATE TABLE tracker_items (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	notes      TEXT,
	due_date   TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	deleted    INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME DEFAULT (datetime('now','localtime'))
);

CREATE TABLE student_tracker_items (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id TEXT NOT NULL,
	name       TEXT NOT NULL,
	due_date   TEXT,
	created_by TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	deleted    INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME DEFAULT (datetime('now','localtime'))
);

CREATE TABLE tracker_responses (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id    TEXT NOT NULL,
	student_name  TEXT NOT NULL,
	item_type     TEXT NOT NULL CHECK(item_type IN ('global','adhoc')),
	item_id       INTEGER NOT NULL,
	item_name     TEXT NOT NULL,
	status        TEXT NOT NULL CHECK(status IN ('done','not_done')),
	notes         TEXT,
	response_date DATE NOT NULL DEFAULT (date('now','localtime')),
	attendance_id INTEGER,
	responded_at  DATETIME DEFAULT (datetime('now','localtime'))
);

CREATE TABLE user_preferences (
	user_id    TEXT NOT NULL,
	pref_key   TEXT NOT NULL,
	pref_value TEXT NOT NULL,
	updated_at DATETIME DEFAULT (datetime('now','localtime')),
	PRIMARY KEY (user_id, pref_key)
);

INSERT INTO parents (id, first_name, last_name, email, phone, notes, row_hash) VALUES
	('P001', 'Parent', 'Alpha', 'p001@example.test', '555-0101', 'Legacy parent', 'rh-p001');
INSERT INTO teachers (id, first_name, last_name, email, phone, subjects, active, row_hash) VALUES
	('T01', 'Teacher', 'Alpha', 't01@example.test', '555-0201', 'Math', 1, 'rh-t01');
INSERT INTO rooms (id, name, capacity, notes, row_hash) VALUES
	('R01', 'Room Alpha', 10, 'Legacy room', 'rh-r01');
INSERT INTO students (id, first_name, last_name, grade, school, parent_id, notes, active, row_hash) VALUES
	('S001', 'Student', 'One', '10', 'Synthetic High', 'P001', 'Legacy student', 1, 'rh-s001');
INSERT INTO schedules (id, day_of_week, start_time, end_time, teacher_id, room_id, subject, student_ids, effective_from, effective_until, row_hash) VALUES
	('SCH01', 'Monday', '09:00', '11:00', 'T01', 'R01', 'Math', 'S001', '2026-01-01', '2026-12-31', 'rh-sch01');
INSERT INTO attendance (id, student_name, device_type, sign_in_time, sign_out_time) VALUES
	(1, 'Student One', 'kiosk', '2026-02-01 09:00:00', '2026-02-01 11:00:00');
INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at) VALUES
	(1, 'S001', 'Student One', 'global', 1, 'Legacy Global Check', 'done', 'ok', '2026-02-01', 1, '2026-02-01 11:00:00'),
	(2, 'S001', 'Student One', 'adhoc', 1, 'Legacy Adhoc Homework', 'not_done', 'retry', '2026-02-01', 1, '2026-02-01 11:00:00');
INSERT INTO user_preferences (user_id, pref_key, pref_value, updated_at) VALUES
	('S001', 'compact_view', 'true', '2026-02-01 09:00:00');
INSERT INTO tracker_items (id, name, notes, due_date, active, deleted, created_at) VALUES
	(1, 'Legacy Global Check', 'Daily check', '2026-02-28', 1, 0, '2026-01-15 08:00:00');
INSERT INTO student_tracker_items (id, student_id, name, due_date, created_by, active, deleted, created_at) VALUES
	(1, 'S001', 'Legacy Adhoc Homework', '2026-02-15', 'T01', 1, 0, '2026-01-20 08:00:00');
