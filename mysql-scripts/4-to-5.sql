ALTER TABLE discussiongo.user ADD COLUMN email VARCHAR(600) DEFAULT '';
ALTER TABLE discussiongo.user ADD COLUMN emailnotifications BOOL DEFAULT 1;
ALTER TABLE discussiongo.user ADD COLUMN lastemail BIGINT UNSIGNED DEFAULT 0;
CREATE TABLE discussiongo.passwordreset (name VARCHAR(600) NOT NULL, token VARCHAR(600) NOT NULL, expires BIGINT UNSIGNED NOT NULL, PRIMARY KEY(name), FOREIGN KEY(name) REFERENCES discussiongo.user(name) ON UPDATE CASCADE ON DELETE CASCADE);
UPDATE discussiongo.meta SET value='MySQL-5' WHERE mkey='version';
