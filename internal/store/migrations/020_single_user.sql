-- One person, one account.
--
-- Until now Knitnox was a server for several people: accounts with roles and
-- token allowances, groups where everybody talked to one AI, invites, shared
-- and personal model providers, an audit log. From here on it is one person's
-- assistant. There is one account, the owner, and every chat is theirs.
--
-- What existed is folded into that:
--   owner      the oldest admin that can sign in (else the oldest admin, else
--              the oldest account). Every other account is removed with all it
--              owned.
--   groups     a group the owner was in becomes one of their own chats, with
--              its messages, memory, note, tasks and tool servers. What others
--              wrote keeps their name in front: "[sam]: ...". Other groups go.
--   providers  the owner's own providers join the one list of providers.
--   feed       every post is private; there is nobody to share one with.

CREATE TABLE single_owner AS
SELECT id FROM users
 ORDER BY (role = 'admin' AND disabled = 0) DESC, (role = 'admin') DESC, id
 LIMIT 1;

-- The groups that stay: the ones the owner is in.
CREATE TABLE kept_groups AS
SELECT t.id FROM threads t
 WHERE t.kind = 'group'
   AND EXISTS (SELECT 1 FROM thread_members tm
                WHERE tm.thread_id = t.id AND tm.user_id = (SELECT id FROM single_owner));

-- In a group the AI read every message as "[name]: text". The name goes into
-- the text now, so the conversation still says who wrote what.
UPDATE messages
   SET content = '[' || COALESCE((SELECT u.username FROM users u WHERE u.id = messages.author_user_id), 'someone') || ']: ' || content
 WHERE role = 'user'
   AND author_user_id IS NOT NULL
   AND thread_id IN (SELECT id FROM kept_groups);

UPDATE threads SET owner_user_id = (SELECT id FROM single_owner) WHERE id IN (SELECT id FROM kept_groups);
UPDATE memories SET user_id = (SELECT id FROM single_owner) WHERE thread_id IN (SELECT id FROM kept_groups);
UPDATE memory_entities SET user_id = (SELECT id FROM single_owner) WHERE thread_id IN (SELECT id FROM kept_groups);
UPDATE memory_relations SET user_id = (SELECT id FROM single_owner) WHERE thread_id IN (SELECT id FROM kept_groups);
UPDATE mcp_servers SET user_id = (SELECT id FROM single_owner) WHERE thread_id IN (SELECT id FROM kept_groups);

-- Pinned and archived were kept per member; they belong to the chat now.
ALTER TABLE threads ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE threads ADD COLUMN archived INTEGER NOT NULL DEFAULT 0;
UPDATE threads SET
       pinned = COALESCE((SELECT tm.pinned FROM thread_members tm
                           WHERE tm.thread_id = threads.id AND tm.user_id = (SELECT id FROM single_owner)), 0),
       archived = COALESCE((SELECT tm.archived FROM thread_members tm
                             WHERE tm.thread_id = threads.id AND tm.user_id = (SELECT id FROM single_owner)), 0);

-- One list of providers. owner_user_id stays in the table (it is part of an
-- index and a foreign key) but is NULL for every row and no longer read.
UPDATE providers SET owner_user_id = NULL WHERE owner_user_id = (SELECT id FROM single_owner);

UPDATE feed_posts SET visibility = 'private';

-- One embedding model for the memory. Where the owner had chosen their own, it
-- wins over the server's, because it is what their memories were indexed with.
INSERT INTO settings(key, value)
SELECT 'embed_provider_id', CAST(ms.embed_provider_id AS TEXT) FROM memory_settings ms
 WHERE ms.user_id = (SELECT id FROM single_owner) AND ms.embed_provider_id IS NOT NULL AND ms.embed_model != ''
    ON CONFLICT(key) DO UPDATE SET value = excluded.value;
INSERT INTO settings(key, value)
SELECT 'embed_model', ms.embed_model FROM memory_settings ms
 WHERE ms.user_id = (SELECT id FROM single_owner) AND ms.embed_provider_id IS NOT NULL AND ms.embed_model != ''
    ON CONFLICT(key) DO UPDATE SET value = excluded.value;
INSERT INTO settings(key, value)
SELECT 'embed_dimensions', CAST(ms.embed_dimensions AS TEXT) FROM memory_settings ms
 WHERE ms.user_id = (SELECT id FROM single_owner) AND ms.embed_provider_id IS NOT NULL AND ms.embed_model != ''
    ON CONFLICT(key) DO UPDATE SET value = excluded.value;

-- Everybody else goes, with their chats, memory, posts, servers and sessions
-- (the foreign keys remove them).
DELETE FROM users WHERE id NOT IN (SELECT id FROM single_owner);
UPDATE users SET role = 'admin', disabled = 0;

-- What is left was written in the owner's chats: it is theirs.
UPDATE runs SET author_user_id = (SELECT id FROM single_owner)
 WHERE author_user_id IS NULL AND EXISTS (SELECT 1 FROM single_owner);
UPDATE messages SET author_user_id = (SELECT id FROM single_owner)
 WHERE role = 'user' AND author_user_id IS NULL AND EXISTS (SELECT 1 FROM single_owner);
UPDATE memories SET said_by = NULL;

-- There is one kind of chat.
ALTER TABLE threads DROP COLUMN kind;
ALTER TABLE threads DROP COLUMN group_notice;
ALTER TABLE threads DROP COLUMN allow_owner_key;

DROP TABLE thread_groups;
DROP TABLE group_settings;
DROP TABLE thread_invites;
DROP TABLE thread_mcp;
DROP TABLE thread_members;
DROP TABLE audit_log;
DROP TABLE memory_settings;

DELETE FROM settings
 WHERE key IN ('allow_signup', 'signup_token_limit', 'signup_period', 'feed_public', 'audit_keep_days');

DROP TABLE kept_groups;
DROP TABLE single_owner;
