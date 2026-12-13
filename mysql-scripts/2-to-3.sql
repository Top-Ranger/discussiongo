ALTER TABLE discussiongo.post ADD COLUMN edited BOOL DEFAULT 0;
CREATE TABLE discussiongo.watch (name TEXT NOT NULL, topic INTEGER NOT NULL, watched BOOL NOT NULL DEFAULT 1, PRIMARY KEY (name, topic));
CREATE TABLE discussiongo.reaction (post INTEGER NOT NULL, name TEXT NOT NULL, PRIMARY KEY (post, name));
CREATE TABLE discussiongo.avatar (name TEXT NOT NULL PRIMARY KEY, data BLOB, contenttype TEXT);
UPDATE discussiongo.meta SET value='MySQL-3' WHERE mkey='version';
