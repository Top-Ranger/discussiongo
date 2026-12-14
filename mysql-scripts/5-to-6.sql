-- 5-to-6.sql: switch database and tables to utf8mb4 and repair mixed-encoding text.
--
-- Old data is mixed: some rows are genuine latin1 (e.g. 'ä' as single byte
-- 0xE4), some are UTF-8 bytes stored raw in latin1 columns by the old app
-- (displayed as mojibake like "ÃŸ"). A binary round-trip fails on the genuine
-- latin1 rows (ERROR 1366, invalid UTF-8), so instead:
--   Step 1 converts every text column latin1 -> utf8mb4. This never fails;
--   genuine latin1 becomes correct, UTF-8-bytes rows become mojibake chars.
--   Step 2 repairs the mojibake rows by re-interpreting their bytes as UTF-8.
-- BLOB columns are not affected.
-- Foreign keys are dropped first because MariaDB refuses to alter columns
-- used in a foreign key (ERROR 1833), and re-added afterwards.
SET FOREIGN_KEY_CHECKS=0;

USE discussiongo;

ALTER DATABASE discussiongo CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- If a previous run stopped midway, text columns may be stuck as
-- VARBINARY/LONGBLOB. Convert those back to a latin1 text type first
-- (byte-preserving); the real BLOB columns (events/files/avatar .data) are
-- left alone.
DELIMITER //
DROP PROCEDURE IF EXISTS discussiongo_unstick_binary;
CREATE PROCEDURE discussiongo_unstick_binary()
BEGIN
	DECLARE done INT DEFAULT 0;
	DECLARE t VARCHAR(64); DECLARE c VARCHAR(64); DECLARE dt VARCHAR(32); DECLARE len BIGINT;
	DECLARE cur CURSOR FOR
		SELECT table_name, column_name, data_type, character_maximum_length
		FROM information_schema.columns
		WHERE table_schema='discussiongo' AND data_type IN ('varbinary','blob','longblob')
		  AND NOT (table_name IN ('events','files','avatar') AND column_name='data');
	DECLARE CONTINUE HANDLER FOR NOT FOUND SET done=1;
	OPEN cur;
	lcur: LOOP
		FETCH cur INTO t, c, dt, len;
		IF done THEN LEAVE lcur; END IF;
		SET @s = CONCAT('ALTER TABLE `discussiongo`.`', t, '` MODIFY `', c, '` ',
			CASE dt WHEN 'varbinary' THEN CONCAT('VARCHAR(', len, ') CHARACTER SET latin1')
			        WHEN 'blob' THEN 'TEXT CHARACTER SET latin1'
			        ELSE 'LONGTEXT CHARACTER SET latin1' END);
		PREPARE st FROM @s; EXECUTE st; DEALLOCATE PREPARE st;
	END LOOP;
	CLOSE cur;
END//
DELIMITER ;
CALL discussiongo_unstick_binary();
DROP PROCEDURE discussiongo_unstick_binary;

ALTER TABLE discussiongo.post DROP FOREIGN KEY IF EXISTS post_ibfk_1;
ALTER TABLE discussiongo.invitations DROP FOREIGN KEY IF EXISTS invitations_ibfk_1;
ALTER TABLE discussiongo.times DROP FOREIGN KEY IF EXISTS times_ibfk_1, DROP FOREIGN KEY IF EXISTS times_ibfk_2;
ALTER TABLE discussiongo.files DROP FOREIGN KEY IF EXISTS files_ibfk_1;
ALTER TABLE discussiongo.watch DROP FOREIGN KEY IF EXISTS watch_ibfk_1, DROP FOREIGN KEY IF EXISTS watch_ibfk_2;
ALTER TABLE discussiongo.reaction DROP FOREIGN KEY IF EXISTS reaction_ibfk_1, DROP FOREIGN KEY IF EXISTS reaction_ibfk_2;
ALTER TABLE discussiongo.avatar DROP FOREIGN KEY IF EXISTS avatar_ibfk_1;
ALTER TABLE discussiongo.passwordreset DROP FOREIGN KEY IF EXISTS passwordreset_ibfk_1;

-- Step 1: latin1 -> utf8mb4 (always succeeds)
ALTER TABLE discussiongo.user MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY salt VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY encodedpasswort VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY comment LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY invitedby VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY email VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.topic MODIFY name TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY creator VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.post MODIFY content LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY poster VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.invitations MODIFY id VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY creator VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.times MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE discussiongo.events MODIFY user VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY topic VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY affecteduser VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.files MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY user VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY topic VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE discussiongo.authtoken MODIFY id VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY user TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE discussiongo.watch MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE discussiongo.reaction MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE discussiongo.avatar MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY contenttype VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.passwordreset MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY token VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE discussiongo.meta MODIFY mkey VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY value VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- Step 2: repair rows that were UTF-8 bytes in latin1 columns (now mojibake).
-- Detection is charset-independent: a row is double-encoded iff its latin1
-- bytes form valid UTF-8 (hex grammar below). The repair CONVERT is only
-- evaluated for matching rows, so it can never hit ERROR 1300.
UPDATE discussiongo.user SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.user SET comment = CONVERT(CAST(CONVERT(comment USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(comment USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.user SET invitedby = CONVERT(CAST(CONVERT(invitedby USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(invitedby USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.user SET email = CONVERT(CAST(CONVERT(email USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(email USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.topic SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.topic SET creator = CONVERT(CAST(CONVERT(creator USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(creator USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.post SET content = CONVERT(CAST(CONVERT(content USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(content USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.post SET poster = CONVERT(CAST(CONVERT(poster USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(poster USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.invitations SET id = CONVERT(CAST(CONVERT(id USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(id USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.invitations SET creator = CONVERT(CAST(CONVERT(creator USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(creator USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.times SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.events SET user = CONVERT(CAST(CONVERT(user USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(user USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.events SET topic = CONVERT(CAST(CONVERT(topic USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(topic USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.events SET affecteduser = CONVERT(CAST(CONVERT(affecteduser USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(affecteduser USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.files SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.files SET user = CONVERT(CAST(CONVERT(user USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(user USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.files SET topic = CONVERT(CAST(CONVERT(topic USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(topic USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.authtoken SET id = CONVERT(CAST(CONVERT(id USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(id USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.authtoken SET user = CONVERT(CAST(CONVERT(user USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(user USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.watch SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.reaction SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.avatar SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.passwordreset SET name = CONVERT(CAST(CONVERT(name USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(name USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.passwordreset SET token = CONVERT(CAST(CONVERT(token USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(token USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.meta SET mkey = CONVERT(CAST(CONVERT(mkey USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(mkey USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;
UPDATE discussiongo.meta SET value = CONVERT(CAST(CONVERT(value USING latin1) AS BINARY) USING utf8mb4) WHERE HEX(CONVERT(value USING latin1)) REGEXP '^([0-7][0-9A-F]|[C-D][0-9A-F][89AB][0-9A-F]|E[0-9A-F][89AB][0-9A-F][89AB][0-9A-F]|F[0-4][89AB][0-9A-F][89AB][0-9A-F][89AB][0-9A-F])*$';
;
;

-- Table defaults, so future columns are utf8mb4 too
ALTER TABLE discussiongo.user CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.topic CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.post CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.invitations CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.times CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.events CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.files CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.authtoken CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.watch CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.reaction CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.avatar CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.passwordreset CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE discussiongo.meta CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.post ADD FOREIGN KEY(topic) REFERENCES topic(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.invitations ADD FOREIGN KEY(creator) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.times ADD FOREIGN KEY(name) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE, ADD FOREIGN KEY(topic) REFERENCES topic(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.files ADD FOREIGN KEY(user) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.watch ADD FOREIGN KEY(name) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE, ADD FOREIGN KEY(topic) REFERENCES topic(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.reaction ADD FOREIGN KEY(post) REFERENCES post(id) ON UPDATE CASCADE ON DELETE CASCADE, ADD FOREIGN KEY(name) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.avatar ADD FOREIGN KEY(name) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE discussiongo.passwordreset ADD FOREIGN KEY(name) REFERENCES user(name) ON UPDATE CASCADE ON DELETE CASCADE;

UPDATE discussiongo.meta SET value='MySQL-6' WHERE mkey='version';

SET FOREIGN_KEY_CHECKS=1;
