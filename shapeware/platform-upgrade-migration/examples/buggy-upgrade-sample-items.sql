-- A legacy ClassGo install that an earlier, buggy build already upgraded
-- (synthetic data only): the KI-3 case. It is the state of
-- legacy-tracker-items.sql after one boot (database.MigrateDB, then
-- database.SeedSampleData) of the build before the KI-1/KI-2 fix, commit
-- 1dd6064, dumped with the sqlite3 shell's .dump on 2026-11-28: the schema is
-- current, task_items holds the 31 sample items and no legacy-derived row,
-- and the legacy rows are still in tracker_items and student_tracker_items.
-- Two tracker responses made since the upgrade were added by hand after the
-- two legacy ones (ids 3 and 4): one to sample item 1 (the same item id as
-- legacy tracker_items #1, so a response's item id is ambiguous here) and a
-- late sign-off to S001's sample item 22.
PRAGMA foreign_keys=OFF;
BEGIN TRANSACTION;
CREATE TABLE attendance (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	student_name  TEXT NOT NULL,
	device_type   TEXT NOT NULL CHECK(device_type IN ('mobile','kiosk')),
	check_in_time  DATETIME DEFAULT (datetime('now','localtime')),
	check_out_time DATETIME
, student_id TEXT NOT NULL DEFAULT '');
INSERT INTO attendance VALUES(1,'Student One','kiosk','2026-02-01 09:00:00','2026-02-01 11:00:00','');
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
, email TEXT, phone TEXT, address TEXT, deleted INTEGER NOT NULL DEFAULT 0, pin_hash TEXT, require_pin INTEGER NOT NULL DEFAULT 0, profile_status TEXT NOT NULL DEFAULT '', dob TEXT, birthplace TEXT, years_in_us TEXT, first_language TEXT, previous_schools TEXT, courses_outside TEXT, personal_pin TEXT, pin_generated_date TEXT, deleted_at DATETIME, deleted_by TEXT, english_name TEXT, package TEXT, major TEXT, enroll_term TEXT, graduation TEXT);
INSERT INTO students VALUES('S001','Student','One','10','Synthetic High','P001','Legacy student',1,'rh-s001',NULL,NULL,NULL,0,NULL,0,'',NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL);
CREATE TABLE parents (
	id         TEXT PRIMARY KEY,
	first_name TEXT NOT NULL,
	last_name  TEXT NOT NULL,
	email      TEXT,
	phone      TEXT,
	notes      TEXT,
	row_hash   TEXT
, address TEXT, deleted INTEGER NOT NULL DEFAULT 0, email2 TEXT, phone2 TEXT, deleted_at DATETIME, deleted_by TEXT);
INSERT INTO parents VALUES('P001','Parent','Alpha','p001@example.test','555-0101','Legacy parent','rh-p001',NULL,0,NULL,NULL,NULL,NULL);
CREATE TABLE teachers (
	id         TEXT PRIMARY KEY,
	first_name TEXT NOT NULL,
	last_name  TEXT NOT NULL,
	email      TEXT,
	phone      TEXT,
	subjects   TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	row_hash   TEXT
, address TEXT, deleted INTEGER NOT NULL DEFAULT 0, deleted_at DATETIME, deleted_by TEXT);
INSERT INTO teachers VALUES('T01','Teacher','Alpha','t01@example.test','555-0201','Math',1,'rh-t01',NULL,0,NULL,NULL);
CREATE TABLE rooms (
	id       TEXT PRIMARY KEY,
	name     TEXT NOT NULL,
	capacity INTEGER,
	notes    TEXT,
	row_hash TEXT
, deleted INTEGER NOT NULL DEFAULT 0, deleted_at DATETIME, deleted_by TEXT);
INSERT INTO rooms VALUES('R01','Room Alpha',10,'Legacy room','rh-r01',0,NULL,NULL);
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
, deleted INTEGER NOT NULL DEFAULT 0, deleted_at DATETIME, deleted_by TEXT, type TEXT NOT NULL DEFAULT 'class');
INSERT INTO schedules VALUES('SCH01','Monday','09:00','11:00','T01','R01','Math','S001','2026-01-01','2026-12-31','rh-sch01',0,NULL,NULL,'class');
CREATE TABLE tracker_items (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	notes      TEXT,
	end_date   TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	deleted    INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME DEFAULT (datetime('now','localtime'))
, start_date TEXT, priority TEXT NOT NULL DEFAULT 'medium', recurrence TEXT NOT NULL DEFAULT 'daily', category TEXT, created_by TEXT NOT NULL DEFAULT 'admin', updated_at DATETIME, requires_signoff INTEGER NOT NULL DEFAULT 1);
INSERT INTO tracker_items VALUES(1,'Legacy Global Check','Daily check','2026-02-28',1,0,'2026-01-15 08:00:00',NULL,'medium','daily',NULL,'admin',NULL,1);
CREATE TABLE student_tracker_items (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	student_id TEXT NOT NULL,
	name       TEXT NOT NULL,
	end_date   TEXT,
	created_by TEXT,
	active     INTEGER NOT NULL DEFAULT 1,
	deleted    INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME DEFAULT (datetime('now','localtime'))
, notes TEXT, start_date TEXT, priority TEXT NOT NULL DEFAULT 'medium', recurrence TEXT NOT NULL DEFAULT 'none', category TEXT, owner_type TEXT NOT NULL DEFAULT 'admin', completed INTEGER NOT NULL DEFAULT 0, completed_at TEXT, completed_by TEXT, updated_at DATETIME, requires_signoff INTEGER NOT NULL DEFAULT 1);
INSERT INTO student_tracker_items VALUES(1,'S001','Legacy Adhoc Homework','2026-02-15','T01',1,0,'2026-01-20 08:00:00',NULL,NULL,'medium','none',NULL,'admin',0,NULL,NULL,NULL,1);
CREATE TABLE IF NOT EXISTS "tracker_responses" (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id    TEXT NOT NULL,
		student_name  TEXT NOT NULL,
		item_type     TEXT NOT NULL CHECK(item_type IN ('global','personal')),
		item_id       INTEGER NOT NULL,
		item_name     TEXT NOT NULL,
		status        TEXT NOT NULL CHECK(status IN ('done','not_done')),
		notes         TEXT,
		response_date DATE NOT NULL DEFAULT (date('now','localtime')),
		attendance_id INTEGER,
		responded_at  DATETIME DEFAULT (datetime('now','localtime')),
		responded_by  TEXT
	, due_date TEXT, is_late INTEGER NOT NULL DEFAULT 0);
INSERT INTO tracker_responses VALUES(1,'S001','Student One','global',1,'Legacy Global Check','done','ok','2026-02-01',1,'2026-02-01 11:00:00',NULL,NULL,0);
INSERT INTO tracker_responses VALUES(2,'S001','Student One','personal',1,'Legacy Adhoc Homework','not_done','retry','2026-02-01',1,'2026-02-01 11:00:00',NULL,NULL,0);
INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, responded_by, due_date, is_late) VALUES
	(3, 'S001', 'Student One', 'global', 1, 'Weighted GPA Update', 'done', 'since upgrade', '2026-03-02', NULL, '2026-03-02 10:00:00', NULL, NULL, 0),
	(4, 'S001', 'Student One', 'personal', 22, 'Algebra Chapter 5 Homework', 'done', 'late', '2026-03-11', NULL, '2026-03-11 10:00:00', 'T01', '2026-03-10', 1);
CREATE TABLE IF NOT EXISTS "user_preferences" (
		user_id    TEXT NOT NULL,
		user_type  TEXT NOT NULL DEFAULT '',
		pref_key   TEXT NOT NULL,
		pref_value TEXT NOT NULL,
		updated_at DATETIME DEFAULT (datetime('now','localtime')),
		PRIMARY KEY (user_id, user_type, pref_key)
	);
INSERT INTO user_preferences VALUES('S001','','compact_view','true','2026-02-01 09:00:00');
CREATE TABLE teacher_attendance (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		teacher_id     TEXT NOT NULL DEFAULT '',
		teacher_name   TEXT NOT NULL,
		device_type    TEXT NOT NULL CHECK(device_type IN ('mobile','kiosk')),
		check_in_time  DATETIME DEFAULT (datetime('now','localtime')),
		check_out_time DATETIME
	);
CREATE TABLE attendance_edits (
		id                    INTEGER PRIMARY KEY AUTOINCREMENT,
		attendance_id         INTEGER NOT NULL,
		user_type             TEXT NOT NULL CHECK(user_type IN ('student','teacher')),
		old_check_in_time     DATETIME,
		new_check_in_time     DATETIME,
		old_check_out_time    DATETIME,
		new_check_out_time    DATETIME,
		reason                TEXT NOT NULL,
		edited_by             TEXT NOT NULL,
		edited_at             DATETIME DEFAULT (datetime('now','localtime'))
	);
CREATE TABLE attendance_meta (
		attendance_id INTEGER PRIMARY KEY,
		student_id    TEXT,
		schedule_id   TEXT
	);
CREATE TABLE import_log (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		filename    TEXT NOT NULL,
		file_hash   TEXT NOT NULL,
		imported_at DATETIME DEFAULT (datetime('now','localtime')),
		row_count   INTEGER
	);
CREATE TABLE task_items (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		scope           INTEGER NOT NULL DEFAULT 1 CHECK(scope IN (1, 2, 3)),
		schedule_id     TEXT,
		student_id      TEXT,
		type            TEXT NOT NULL DEFAULT 'task',
		name            TEXT NOT NULL,
		notes           TEXT,
		start_date      TEXT,
		end_date        TEXT,
		priority        TEXT NOT NULL DEFAULT 'medium',
		recurrence      TEXT NOT NULL DEFAULT 'daily',
		category        TEXT,
		criteria        TEXT,
		group_id        TEXT,
		group_order     INTEGER,
		created_by      TEXT NOT NULL DEFAULT 'admin',
		owner_type      TEXT NOT NULL DEFAULT 'admin',
		completed       INTEGER NOT NULL DEFAULT 0,
		completed_at    TEXT,
		completed_by    TEXT,
		active          INTEGER NOT NULL DEFAULT 1,
		deleted         INTEGER NOT NULL DEFAULT 0,
		deleted_at      DATETIME,
		deleted_by      TEXT,
		created_at      DATETIME DEFAULT (datetime('now','localtime')),
		updated_at      DATETIME DEFAULT (datetime('now','localtime')),
		legacy_table    TEXT,
		legacy_id       INTEGER
	);
INSERT INTO task_items VALUES(1,1,NULL,NULL,'task','Weighted GPA Update','Record current weighted GPA',NULL,NULL,'high','monthly','GPA',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(2,1,NULL,NULL,'task','Unweighted GPA Update','Record current unweighted GPA',NULL,NULL,'high','monthly','GPA',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(3,1,NULL,NULL,'task','PSAT 8/9 Score','Record English, Math, Total scores',NULL,NULL,'medium','none','PSAT',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(4,1,NULL,NULL,'task','PSAT 10 Score','Record English, Math, Total scores',NULL,NULL,'medium','none','PSAT',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(5,1,NULL,NULL,'task','PSAT 11 (NMSQT) Score','Record English, Math, Total scores',NULL,NULL,'high','none','PSAT',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(6,1,NULL,NULL,'task','SAT Score (1st Attempt)','Record Month/Year, English, Math, Total',NULL,NULL,'high','none','SAT',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(7,1,NULL,NULL,'task','SAT Score (2nd Attempt)','Record Month/Year, English, Math, Total',NULL,NULL,'medium','none','SAT',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(8,1,NULL,NULL,'task','AP Exam Score','Record subject and score (1-5)',NULL,NULL,'high','none','AP',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(9,1,NULL,NULL,'task','AP Course (In-Progress)','Record current AP courses',NULL,NULL,'medium','none','AP',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(10,1,NULL,NULL,'task','AMC/AIME Score','Record grade level and score',NULL,NULL,'medium','none','Math Competition',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(11,1,NULL,NULL,'task','Talents & Instruments','Update instruments, art, etc.',NULL,NULL,'low','monthly','Extracurricular',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(12,1,NULL,NULL,'task','Club Activities','E.g., National Honor Society',NULL,NULL,'low','monthly','Extracurricular',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(13,1,NULL,NULL,'task','Sports','E.g., Tennis Captain, JV',NULL,NULL,'low','monthly','Extracurricular',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(14,1,NULL,NULL,'task','Leadership Roles','E.g., ASB, Student Council',NULL,NULL,'low','monthly','Extracurricular',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(15,1,NULL,NULL,'task','Volunteer Work','E.g., Tutoring, Library, Retirement Home',NULL,NULL,'low','monthly','Extracurricular',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(16,1,NULL,NULL,'task','Awards & Honors','Academic or non-academic awards',NULL,NULL,'medium','monthly','College Prep',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(17,1,NULL,NULL,'task','Internship Update','Record internship details',NULL,NULL,'medium','none','College Prep',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(18,1,NULL,NULL,'task','Summer Experience','Camps, courses, volunteering, travel',NULL,NULL,'medium','none','College Prep',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(19,1,NULL,NULL,'task','College Major Interest','Potential majors and career plans',NULL,NULL,'low','none','College Prep',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(20,1,NULL,NULL,'task','Hobbies & Interests','Update hobbies and interests',NULL,NULL,'low','none','Personal',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(21,1,NULL,NULL,'task','Favorite Subjects','Current favorite subjects',NULL,NULL,'low','none','Personal',NULL,NULL,NULL,'admin','admin',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(22,3,NULL,'S001','todo','Algebra Chapter 5 Homework',NULL,NULL,NULL,'high','none','Math',NULL,NULL,NULL,'T01','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(23,3,NULL,'S001','todo','Essay Draft: My Summer',NULL,NULL,NULL,'medium','none','English',NULL,NULL,NULL,'T02','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(24,3,NULL,'S002','todo','Geometry Worksheet',NULL,NULL,NULL,'medium','weekly','Math',NULL,NULL,NULL,'T01','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(25,3,NULL,'S003','todo','Book Report: Charlotte''s Web',NULL,NULL,NULL,'high','none','Reading',NULL,NULL,NULL,'T02','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(26,3,NULL,'S004','todo','Spelling Practice List 12',NULL,NULL,NULL,'low','daily','English',NULL,NULL,NULL,'T02','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(27,3,NULL,'S005','todo','Science Fair Proposal',NULL,NULL,NULL,'high','none','Science',NULL,NULL,NULL,'T01','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(28,3,NULL,'S007','todo','Python Coding Challenge',NULL,NULL,NULL,'medium','weekly','Computer Science',NULL,NULL,NULL,'T03','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(29,3,NULL,'','task','Weekly Vocabulary Review',NULL,NULL,NULL,'medium','weekly','English',NULL,NULL,NULL,'T02','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(30,3,NULL,'','task','Math Drill Template',NULL,NULL,NULL,'high','daily','Math',NULL,NULL,NULL,'T01','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
INSERT INTO task_items VALUES(31,3,NULL,'','task','Lab Report Template',NULL,NULL,NULL,'medium','none','Science',NULL,NULL,NULL,'T01','teacher',0,NULL,NULL,1,0,NULL,NULL,'2026-11-28 05:55:45','2026-11-28 05:55:45',NULL,NULL);
CREATE TABLE task_groups (
		id             TEXT PRIMARY KEY,
		name           TEXT NOT NULL,
		min_required   INTEGER,
		enforce_order  INTEGER NOT NULL DEFAULT 0
	);
CREATE TABLE checkin_audit (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		attendance_id INTEGER,
		student_name  TEXT NOT NULL,
		student_id    TEXT,
		device_type   TEXT NOT NULL,
		client_ip     TEXT NOT NULL,
		fingerprint   TEXT,
		device_id     TEXT,
		action        TEXT NOT NULL CHECK(action IN ('checkin','checkout')),
		created_at    DATETIME DEFAULT (datetime('now','localtime')),
		flagged       INTEGER NOT NULL DEFAULT 0,
		flag_reason   TEXT
	);
CREATE TABLE report_subscriptions (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id     TEXT NOT NULL,
		user_type   TEXT NOT NULL,
		report_type TEXT NOT NULL,
		frequency   TEXT NOT NULL CHECK(frequency IN ('weekly','biweekly','monthly')),
		day_of_week TEXT NOT NULL DEFAULT 'friday',
		channel     TEXT NOT NULL DEFAULT 'email' CHECK(channel IN ('email','text','chat')),
		active      INTEGER NOT NULL DEFAULT 1,
		created_at  DATETIME DEFAULT (datetime('now','localtime')),
		updated_at  DATETIME DEFAULT (datetime('now','localtime'))
	);
CREATE TABLE timeoff (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id       TEXT NOT NULL,
		user_type     TEXT NOT NULL DEFAULT '',
		date          TEXT NOT NULL,
		type          TEXT NOT NULL CHECK(type IN ('holiday','sick','personal')),
		schedule_type TEXT NOT NULL DEFAULT '',
		hours         REAL NOT NULL DEFAULT 0,
		notes         TEXT,
		created_by    TEXT,
		created_at    DATETIME DEFAULT (datetime('now','localtime')),
		UNIQUE(user_id, user_type, date, schedule_type)
	);
CREATE TABLE users (
		username       TEXT PRIMARY KEY,
		password_hash  TEXT NOT NULL,
		nickname       TEXT NOT NULL DEFAULT '',
		email          TEXT NOT NULL DEFAULT '',
		created_at     DATETIME DEFAULT (datetime('now','localtime')),
		updated_at     DATETIME DEFAULT (datetime('now','localtime'))
	);
INSERT INTO sqlite_sequence VALUES('attendance',1);
INSERT INTO sqlite_sequence VALUES('tracker_items',1);
INSERT INTO sqlite_sequence VALUES('student_tracker_items',1);
INSERT INTO sqlite_sequence VALUES('tracker_responses',2);
INSERT INTO sqlite_sequence VALUES('task_items',31);
CREATE INDEX idx_tr_student_date ON tracker_responses(student_id, response_date);
CREATE INDEX idx_tr_attendance ON tracker_responses(attendance_id);
CREATE INDEX idx_attendance_date ON attendance(date(check_in_time));
CREATE INDEX idx_teacher_attendance_date ON teacher_attendance(date(check_in_time));
CREATE INDEX idx_attendance_edits_row ON attendance_edits(attendance_id, user_type);
CREATE INDEX idx_schedules_day ON schedules(day_of_week);
CREATE INDEX idx_schedules_room ON schedules(room_id);
CREATE INDEX idx_schedules_teacher ON schedules(teacher_id);
CREATE INDEX idx_sti_student ON student_tracker_items(student_id);
CREATE INDEX idx_sti_created_by ON student_tracker_items(created_by);
CREATE INDEX idx_task_items_scope ON task_items(scope);
CREATE INDEX idx_task_items_student ON task_items(student_id) WHERE student_id IS NOT NULL;
CREATE INDEX idx_task_items_schedule ON task_items(schedule_id) WHERE schedule_id IS NOT NULL;
CREATE INDEX idx_task_items_created_by ON task_items(created_by);
CREATE INDEX idx_task_items_group ON task_items(group_id) WHERE group_id IS NOT NULL;
CREATE INDEX idx_tr_due_date ON tracker_responses(student_id, due_date);
CREATE INDEX idx_audit_ip_date ON checkin_audit(client_ip, date(created_at));
CREATE INDEX idx_audit_flagged ON checkin_audit(flagged) WHERE flagged = 1;
CREATE INDEX idx_audit_device ON checkin_audit(client_ip, fingerprint, device_id, date(created_at));
CREATE INDEX idx_report_sub_user ON report_subscriptions(user_id, user_type);
CREATE INDEX idx_report_sub_active ON report_subscriptions(active) WHERE active = 1;
CREATE INDEX idx_timeoff_user ON timeoff(user_id, user_type);
CREATE INDEX idx_timeoff_date ON timeoff(date);
COMMIT;
