-- Seed student attendance rows
INSERT INTO attendance (id, student_id, student_name, device_type, check_in_time, check_out_time)
VALUES (1, 'S001', 'Alice Wang', 'kiosk', '2024-02-01 09:00:00', '2024-02-01 09:30:00'),
       (2, 'S002', 'Bob Wang', 'mobile', '2024-02-01 10:00:00', '2024-02-01 11:30:00'),
       (3, 'S003', 'Carlos Garcia', 'kiosk', '2024-02-02 09:15:00', NULL),
       (4, 'S001', 'Alice Wang', 'mobile', '2024-02-03 14:00:00', '2024-02-03 15:00:00');

-- Seed teacher attendance rows
INSERT INTO teacher_attendance (id, teacher_id, teacher_name, device_type, check_in_time, check_out_time)
VALUES (1, 'T01', 'Sarah Smith', 'kiosk', '2024-02-01 08:45:00', '2024-02-01 12:00:00'),
       (2, 'T02', 'James Johnson', 'kiosk', '2024-02-02 09:00:00', NULL);

-- Attendance metadata linking student attendance to schedule and student
-- Row 1: S001 in SCH001 (taught by T01)
-- Row 2: Intentionally omitted to test attendance_meta filtering behavior
-- Row 3: S003 in SCH003 (taught by T02)
-- Row 4: S001 in SCH005 (taught by T01)
INSERT INTO attendance_meta (attendance_id, student_id, schedule_id)
VALUES (1, 'S001', 'SCH001'),
       (3, 'S003', 'SCH003'),
       (4, 'S001', 'SCH005');
