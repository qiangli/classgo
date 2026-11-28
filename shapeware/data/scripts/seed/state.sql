INSERT INTO attendance (student_id, student_name, device_type, check_in_time, check_out_time)
VALUES ('S001', 'Alice Wang', 'kiosk', '2024-02-01 09:00:00', '2024-02-01 09:30:00'),
       ('S002', 'Bob Wang', 'mobile', '2024-02-02 10:00:00', NULL);
INSERT INTO teacher_attendance (teacher_id, teacher_name, device_type, check_in_time, check_out_time)
VALUES ('T01', 'Sarah Smith', 'kiosk', '2024-02-01 10:00:00', '2024-02-01 11:00:00');
INSERT INTO import_log (filename, file_hash, row_count)
VALUES ('fixture.csv', 'fixture-only', 1);
