-- Synthetic seed of the checkin surface: one class-scoped to-do that requires
-- sign-off, for the students of schedule SCH009 (S008 Henry Kim, S010 Jack
-- Brown). ClassGo's own sample seeds no class-scoped item. Applied once by the
-- launcher, after the app has created its database.
INSERT INTO task_items (scope, schedule_id, type, name, priority, recurrence, category, created_by, owner_type, active)
VALUES (2, 'SCH009', 'todo', 'Reading Log Sign-off', 'high', 'none', 'Reading', 'T02', 'teacher', 1);
