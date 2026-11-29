DELETE FROM task_items;
DELETE FROM sqlite_sequence WHERE name = 'task_items';

INSERT INTO task_items (id, scope, schedule_id, student_id, type, name, notes, start_date, end_date, priority, recurrence, category, criteria, created_by, owner_type, active)
VALUES
  (1, 1, NULL, NULL, 'todo', 'Daily Reading Log', 'Bring signed log', '2026-04-13', '2026-04-17', 'high', 'daily', 'Reading', NULL, 'admin', 'admin', 1),
  (2, 1, NULL, NULL, 'task', 'Upper Grade Portfolio', 'Grades 8 and up', NULL, NULL, 'medium', 'monthly', 'College Prep', '{"grade_min":8}', 'admin', 'admin', 1),
  (3, 2, 'SCH001', NULL, 'todo', 'Math Warmup', 'Monday set', NULL, NULL, 'medium', 'weekly', 'Math', NULL, 'T01', 'teacher', 1),
  (4, 3, NULL, 'S001', 'todo', 'Algebra Chapter 5', 'Odd problems', '2026-04-13', '2026-04-17', 'high', 'none', 'Math', NULL, 'T01', 'teacher', 1),
  (5, 3, NULL, 'S002', 'todo', 'Essay Outline', 'Three paragraphs', NULL, NULL, 'medium', 'none', 'English', NULL, 'T02', 'teacher', 1),
  (6, 3, NULL, '', 'todo', 'Lab Report Template', 'Reusable template', NULL, NULL, 'low', 'none', 'Science', NULL, 'T01', 'teacher', 1);

INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, responded_by)
VALUES
  (1, 'S001', 'Alice Wang', 'global', 1, 'Daily Reading Log', 'done', '20 pages', '2026-04-13', 101, '2026-04-13 16:00:00', ''),
  (2, 'S001', 'Alice Wang', 'global', 1, 'Daily Reading Log', 'done', '25 pages', '2026-04-14', 102, '2026-04-14 16:00:00', ''),
  (3, 'S001', 'Alice Wang', 'global', 1, 'Daily Reading Log', 'not_done', 'forgot log', '2026-04-15', 103, '2026-04-15 16:00:00', ''),
  (4, 'S001', 'Alice Wang', 'global', 1, 'Daily Reading Log', 'done', '30 pages', '2026-04-16', 104, '2026-04-16 16:00:00', ''),
  (5, 'S002', 'Bob Wang', 'global', 1, 'Daily Reading Log', 'done', '15 pages', '2026-04-13', 105, '2026-04-13 16:30:00', '');
