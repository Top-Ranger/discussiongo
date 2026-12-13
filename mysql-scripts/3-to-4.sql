ALTER TABLE discussiongo.post ADD COLUMN editedtime BIGINT UNSIGNED DEFAULT 0;
UPDATE discussiongo.meta SET value='MySQL-4' WHERE mkey='version';
