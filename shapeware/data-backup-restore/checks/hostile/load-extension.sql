-- Hostile: an INSERT that calls load_extension() to load native code.
INSERT INTO rooms (id, name, deleted) VALUES (load_extension('hostile'), 'Room', 0);
