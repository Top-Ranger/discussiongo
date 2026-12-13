-- 5-to-6.sql: switch database and tables to utf8mb4 and repair text that was
-- stored as UTF-8 bytes in latin1 columns (shown as mojibake like "ÃŸ").
-- The two-step MODIFY via a binary type reinterprets the stored bytes as
-- UTF-8 without a lossy latin1 conversion. BLOB columns are not affected.
-- Foreign keys are dropped first because MariaDB refuses to alter columns
-- used in a foreign key (ERROR 1833), and re-added afterwards.
SET FOREIGN_KEY_CHECKS=0;

ALTER DATABASE discussiongo CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.post DROP FOREIGN KEY post_ibfk_1;
ALTER TABLE discussiongo.invitations DROP FOREIGN KEY invitations_ibfk_1;
ALTER TABLE discussiongo.times DROP FOREIGN KEY times_ibfk_1, DROP FOREIGN KEY times_ibfk_2;
ALTER TABLE discussiongo.files DROP FOREIGN KEY files_ibfk_1;
ALTER TABLE discussiongo.watch DROP FOREIGN KEY watch_ibfk_1, DROP FOREIGN KEY watch_ibfk_2;
ALTER TABLE discussiongo.reaction DROP FOREIGN KEY reaction_ibfk_1, DROP FOREIGN KEY reaction_ibfk_2;
ALTER TABLE discussiongo.avatar DROP FOREIGN KEY avatar_ibfk_1;
ALTER TABLE discussiongo.passwordreset DROP FOREIGN KEY passwordreset_ibfk_1;

ALTER TABLE discussiongo.user MODIFY name VARBINARY(600) NOT NULL, MODIFY salt VARBINARY(600), MODIFY encodedpasswort VARBINARY(600), MODIFY comment LONGBLOB, MODIFY invitedby VARBINARY(600), MODIFY email VARBINARY(600);
ALTER TABLE discussiongo.user MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY salt VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY encodedpasswort VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY comment LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY invitedby VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY email VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.topic MODIFY name LONGBLOB, MODIFY creator VARBINARY(600);
ALTER TABLE discussiongo.topic MODIFY name TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY creator VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.post MODIFY content LONGBLOB, MODIFY poster VARBINARY(600);
ALTER TABLE discussiongo.post MODIFY content LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY poster VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.invitations MODIFY id VARBINARY(600) NOT NULL, MODIFY creator VARBINARY(600);
ALTER TABLE discussiongo.invitations MODIFY id VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY creator VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.times MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.times MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.events MODIFY user VARBINARY(600) NOT NULL, MODIFY topic VARBINARY(600), MODIFY affecteduser VARBINARY(600);
ALTER TABLE discussiongo.events MODIFY user VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY topic VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci, MODIFY affecteduser VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.files MODIFY name VARBINARY(600) NOT NULL, MODIFY user VARBINARY(600) NOT NULL, MODIFY topic VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.files MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY user VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY topic VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.authtoken MODIFY id VARBINARY(600) NOT NULL, MODIFY user LONGBLOB NOT NULL;
ALTER TABLE discussiongo.authtoken MODIFY id VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY user TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.watch MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.watch MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.reaction MODIFY name VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.reaction MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.avatar MODIFY name VARBINARY(600) NOT NULL, MODIFY contenttype VARBINARY(600);
ALTER TABLE discussiongo.avatar MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY contenttype VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

ALTER TABLE discussiongo.passwordreset MODIFY name VARBINARY(600) NOT NULL, MODIFY token VARBINARY(600) NOT NULL;
ALTER TABLE discussiongo.passwordreset MODIFY name VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY token VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;

ALTER TABLE discussiongo.meta MODIFY mkey VARBINARY(600) NOT NULL, MODIFY value VARBINARY(600);
ALTER TABLE discussiongo.meta MODIFY mkey VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY value VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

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
