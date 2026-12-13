ALTER TABLE discussiongo.post ADD COLUMN edited BOOL DEFAULT 0;
CREATE TABLE discussiongo.watch (name VARCHAR(600) NOT NULL, topic INTEGER NOT NULL, watched BOOL NOT NULL DEFAULT 1, PRIMARY KEY (name, topic));
CREATE TABLE discussiongo.reaction (post INTEGER NOT NULL, name VARCHAR(600) NOT NULL, PRIMARY KEY (post, name));
CREATE TABLE discussiongo.avatar (name VARCHAR(600) NOT NULL PRIMARY KEY, data BLOB, contenttype TEXT);
UPDATE discussiongo.meta SET value='MySQL-3' WHERE mkey='version';
