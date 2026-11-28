-- Hostile: an ATTACH in the target part.
INSERT INTO rooms (id, name, deleted) VALUES ('R01', 'Room One', 0);
-- @target
ATTACH DATABASE ':memory:' AS other;
