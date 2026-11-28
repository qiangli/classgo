-- Hostile: an ATTACH after an INSERT whose strings hold semicolons.
INSERT INTO rooms (id, name, deleted) VALUES ('R;1', 'semi; colon', 0); ATTACH DATABASE ':memory:' AS other;
