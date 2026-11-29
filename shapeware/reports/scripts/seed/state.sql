-- Deterministic synthetic state for ClassGo Reports (App H) lift.
-- Keeps the CSV-imported roster (with two synthetic student edge cases)
-- and replaces task/tracker/attendance/audit/timeoff rows with fixed Feb 2026 data.

DELETE FROM tracker_responses;
DELETE FROM attendance_meta;
DELETE FROM attendance;
DELETE FROM teacher_attendance;
DELETE FROM checkin_audit;
DELETE FROM timeoff;
DELETE FROM task_items;
DELETE FROM report_subscriptions;

-- Additional synthetic students to verify active=1 AND deleted=0 filtering:
-- S013 belongs to P002 with active=0, deleted=0 (excluded by GetParentStudentIDs, included in GetAllActiveStudentIDs).
-- S014 belongs to P001 with active=1, deleted=1 (excluded everywhere).
INSERT INTO students (id, first_name, last_name, grade, school, parent_id, dob, profile_status, active, deleted) VALUES
    ('S013', 'Inactive', 'Garcia', '11', 'Lincoln High', 'P002', '2009-04-12', 'complete', 0, 0),
    ('S014', 'Deleted', 'Wang', '10', 'Lincoln High', 'P001', '2010-02-02', 'complete', 1, 1);

-- Mark SCH003 (T02) as 'tutoring' so timesheets exercise multiple schedule types.
UPDATE schedules SET type = 'tutoring' WHERE id = 'SCH003';

-- Student attendance in Feb 2026:
-- Prior week (2026-02-02..2026-02-08): S001 on Feb 2, Feb 4 (7 days before Feb 11), Feb 5.
-- Target week (2026-02-09..2026-02-15):
--   S001 attends 4 days (consistent, 2-day streak ending 2026-02-15).
--   S002 attends 1 day on 2026-02-11 with open session (check_out_time NULL; sporadic & new student).
--   S003 attends 2 days: Feb 10 (with SCH003 meta) and Feb 11 (without meta).
INSERT INTO attendance (id, student_id, student_name, device_type, check_in_time, check_out_time) VALUES
    (1, 'S001', 'Alice Wang', 'kiosk', '2026-02-04 09:00:00', '2026-02-04 11:00:00'),
    (2, 'S001', 'Alice Wang', 'kiosk', '2026-02-09 09:00:00', '2026-02-09 11:00:00'),
    (3, 'S001', 'Alice Wang', 'mobile', '2026-02-11 14:00:00', '2026-02-11 16:00:00'),
    (4, 'S001', 'Alice Wang', 'kiosk', '2026-02-14 10:00:00', '2026-02-14 12:00:00'),
    (5, 'S001', 'Alice Wang', 'kiosk', '2026-02-15 10:00:00', '2026-02-15 11:30:00'),
    (6, 'S002', 'Bob Wang', 'kiosk', '2026-02-11 14:05:00', NULL),
    (7, 'S003', 'Carlos Garcia', 'mobile', '2026-02-10 10:00:00', '2026-02-10 11:30:00'),
    (8, 'S003', 'Carlos Garcia', 'mobile', '2026-02-11 10:00:00', '2026-02-11 11:00:00'),
    (9, 'S001', 'Alice Wang', 'kiosk', '2026-02-02 09:00:00', '2026-02-02 11:00:00'),
    (10, 'S001', 'Alice Wang', 'kiosk', '2026-02-05 09:00:00', '2026-02-05 11:00:00');

INSERT INTO attendance_meta (attendance_id, student_id, schedule_id) VALUES
    (1, 'S001', 'SCH002'),
    (2, 'S001', 'SCH001'),
    (3, 'S001', 'SCH002'),
    (4, 'S001', 'SCH001'),
    (5, 'S001', 'SCH001'),
    (6, 'S002', 'SCH002'),
    (7, 'S003', 'SCH003'),
    (9, 'S001', 'SCH001'),
    (10, 'S001', 'SCH002');

-- Teacher attendance on 2026-02-11 (merged into admin-daily-attendance records).
INSERT INTO teacher_attendance (id, teacher_id, teacher_name, device_type, check_in_time, check_out_time) VALUES
    (1, 'T01', 'Sarah Smith', 'kiosk', '2026-02-11 08:45:00', '2026-02-11 16:15:00');

-- Fixed-date task items (replacing startup SeedSampleData items).
INSERT INTO task_items (id, scope, student_id, type, name, notes, start_date, end_date, priority, recurrence, category, created_by, owner_type, completed, active, deleted, created_at, updated_at) VALUES
    (1, 1, NULL, 'todo', 'Weekly Goal Check', 'Center-wide reflection', '2026-02-01', '2026-02-28', 'medium', 'weekly', 'Reflection', 'admin', 'admin', 0, 1, 0, '2026-02-01 08:00:00', '2026-02-01 08:00:00'),
    (2, 3, 'S001', 'todo', 'Algebra Problem Set', 'Complete odd problems', '2026-02-09', '2026-02-15', 'high', 'none', 'Math', 'T01', 'teacher', 0, 1, 0, '2026-02-10 09:00:00', '2026-02-10 09:00:00'),
    (3, 3, 'S002', 'todo', 'Science Lab Prep', 'Read lab safety sheet', '2026-02-09', '2026-02-15', 'medium', 'none', 'Science', 'T01', 'teacher', 0, 1, 0, '2026-02-11 09:00:00', '2026-02-11 09:00:00'),
    (4, 3, 'S001', 'task', 'Essay Outline', 'Draft three-point thesis', '2026-02-10', '2026-02-18', 'high', 'none', 'Writing', 'T01', 'teacher', 0, 1, 0, '2026-02-10 10:00:00', '2026-02-10 10:00:00'),
    (5, 3, 'S003', 'task', 'Reading Chapter 4', 'Summarize main idea', '2026-02-10', '2026-02-19', 'medium', 'none', 'Reading', 'T02', 'teacher', 0, 1, 0, '2026-02-10 11:00:00', '2026-02-10 11:00:00');

-- Tracker responses.
INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, due_date, is_late) VALUES
    (1, 'S001', 'Alice Wang', 'global', 1, 'Weekly Goal Check', 'done', 'Week 1 goals met', '2026-02-04', 1, '2026-02-04 11:00:00', '2026-02-04', 0),
    (2, 'S001', 'Alice Wang', 'global', 1, 'Weekly Goal Check', 'done', 'Week 2 goals met', '2026-02-09', 2, '2026-02-09 11:00:00', '2026-02-09', 0),
    (3, 'S001', 'Alice Wang', 'personal', 2, 'Algebra Problem Set', 'done', 'Submitted late', '2026-02-11', 3, '2026-02-11 16:00:00', '2026-02-10', 1),
    (4, 'S002', 'Bob Wang', 'personal', 3, 'Science Lab Prep', 'not_done', 'Left notebook at home', '2026-02-11', 6, '2026-02-11 15:00:00', '2026-02-10', 1),
    (5, 'S003', 'Carlos Garcia', 'global', 1, 'Weekly Goal Check', 'done', 'Completed reading goal', '2026-02-10', 7, '2026-02-10 11:30:00', '2026-02-10', 0);

-- Check-in audit flags (S002 repeat offender in target week; S001 historical Jan flag).
INSERT INTO checkin_audit (id, attendance_id, student_name, student_id, device_type, client_ip, fingerprint, device_id, action, created_at, flagged, flag_reason) VALUES
    (1, 6, 'Bob Wang', 'S002', 'mobile', '10.0.0.50', 'fp-alpha', 'dev-1', 'checkin', '2026-02-10 14:00:00', 1, 'Same device checked in multiple students within 5 minutes'),
    (2, 6, 'Bob Wang', 'S002', 'mobile', '10.0.0.50', 'fp-alpha', 'dev-1', 'checkin', '2026-02-11 14:05:00', 1, 'Same device checked in 3+ different students today'),
    (3, 1, 'Alice Wang', 'S001', 'mobile', '10.0.0.99', 'fp-beta', 'dev-2', 'checkin', '2026-01-15 09:00:00', 1, 'Same device checked in multiple students within 5 minutes'),
    (4, 2, 'Alice Wang', 'S001', 'kiosk', '10.0.0.10', '', '', 'checkin', '2026-02-09 09:00:00', 0, '');

-- Staff time off: T01 takes 1.0h sick leave on Wednesday 2026-02-11 for 'class' schedule.
INSERT INTO timeoff (id, user_id, user_type, date, type, schedule_type, hours, notes, created_by, created_at) VALUES
    (1, 'T01', 'teacher', '2026-02-11', 'sick', 'class', 1.0, 'Synthetic appointment', 'admin', '2026-02-01 08:00:00');
