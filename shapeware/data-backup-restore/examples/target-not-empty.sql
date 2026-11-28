-- Restore fills only empty tables: the backup holds two rooms and one
-- parent; the target already holds another parent. Synthetic data only.
INSERT INTO rooms (id, name, capacity, deleted) VALUES
  ('R01', 'Room One', 8, 0),
  ('R02', 'Room Two', 12, 0);
INSERT INTO parents (id, first_name, last_name, deleted) VALUES
  ('P001', 'Parent', 'Alpha', 0);
-- @target
INSERT INTO parents (id, first_name, last_name, deleted) VALUES
  ('P999', 'Existing', 'Parent', 0);
