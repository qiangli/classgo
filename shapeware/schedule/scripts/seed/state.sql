UPDATE rooms SET deleted = 1 WHERE id = 'R90';
INSERT INTO schedules (id, day_of_week, start_time, end_time, teacher_id, room_id, subject, student_ids, effective_from, effective_until, type, deleted) VALUES
('SCH012', 'Saturday', '10:00', '11:00', 'T01', 'R01', 'saturday math', 'S001', '2026-01-06', '', 'class', 0),
('SCH013', 'Sunday', '10:00', '11:00', 'T02', 'R02', 'sunday reading', 'S003', '2026-01-06', '', 'class', 0),
('SCH014', 'Monday', '15:30', '17:00', 'T01', 'R01', 'future math', 'S001', '2099-01-01', '', 'class', 0),
('SCH015', 'Monday', '15:30', '17:00', 'T01', 'R01', 'past math', 'S001', '2020-01-01', '2020-12-31', 'class', 0),
('SCH016', 'Tuesday', '16:30', '17:30', 'T03', 'R02', 'art', 'S005', '2026-01-06', '', 'class', 0),
('SCH017', 'Tuesday', '16:00', '17:30', 'T02', 'R04', 'office hours', 'S007', '2026-01-06', '', 'office', 0),
('SCH018', 'Thursday', '16:00', '17:00', 'T03', 'R04', 'study hall', 'S008', '2026-01-06', '', 'class', 0),
('SCH019', 'Tuesday', '10:00', '11:00', 'T02', 'R91', 'pod tutoring', '', '2026-01-06', '', 'tutoring', 0),
('SCH020', 'Monday', '15:30', '17:00', 'T01', 'R01', 'deleted class', 'S001', '2026-01-06', '', 'class', 1);
