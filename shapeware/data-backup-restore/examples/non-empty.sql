-- Control: the same people, every TEXT NOT NULL column non-empty.
-- Synthetic data only.
INSERT INTO students (id, first_name, last_name, profile_status, active, deleted) VALUES
  ('S001', 'Student', 'NonEmpty', 'complete', 1, 0),
  ('S002', 'Student', 'AlsoSet', 'pending', 1, 0);
INSERT INTO users (username, password_hash, nickname, email, created_at, updated_at) VALUES
  ('u1', 'synthetic-hash-1', 'User One', 'u1@example.test', '2026-02-01 08:00:00', '2026-02-01 08:00:00'),
  ('u2', 'synthetic-hash-2', 'User Two', 'u2@example.test', '2026-02-01 08:00:00', '2026-02-01 08:00:00');
INSERT INTO attendance (id, student_id, student_name, device_type, check_in_time) VALUES
  (1, 'S001', 'Student NonEmpty', 'kiosk', '2026-02-11 09:00:00'),
  (2, 'S002', 'Student AlsoSet', 'kiosk', '2026-02-11 09:05:00');
