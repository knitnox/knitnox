-- The chat is the only unit.
--
-- Until now a person had three more things beside their chats: agents (saved
-- background workers), the Plan Book (projects and tasks) and one long-term
-- memory. From here on every chat carries its own:
--   memory  facts, things and connections (memories.thread_id)
--   note    one short text the AI and the owner both edit (threads.note)
--   tasks   a to-do list (thread_tasks)
--   alarm   a time and a prompt; when it rings the AI works in the chat with a
--           fresh context (thread_alarms, runs.kind = 'alarm')
-- A personal chat can read the memory of its owner's other chats.
--
-- What existed moves into chats: an agent's chat becomes a normal chat with an
-- alarm, every Plan Book project becomes a chat with tasks, and a person's old
-- memory becomes the memory of one chat called "Earlier memory".

ALTER TABLE threads ADD COLUMN note TEXT NOT NULL DEFAULT '';
-- chat = a turn somebody sent; alarm = a wake-up started by the chat's alarm.
ALTER TABLE runs ADD COLUMN kind TEXT NOT NULL DEFAULT 'chat';

-- status: todo | doing | done. due_date is a calendar day (YYYY-MM-DD) in the
-- chat owner's time zone, '' = no date.
CREATE TABLE thread_tasks (
    id         INTEGER PRIMARY KEY,
    thread_id  INTEGER NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    title      TEXT    NOT NULL,
    notes      TEXT    NOT NULL DEFAULT '',
    status     TEXT    NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'doing', 'done')),
    due_date   TEXT    NOT NULL DEFAULT '',
    created_by TEXT    NOT NULL DEFAULT 'user' CHECK (created_by IN ('user', 'ai')),
    created_at TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX thread_tasks_thread ON thread_tasks(thread_id, status);

-- A row = the chat has an alarm. wake_at is UTC. repeat_minutes 0 = ring once
-- (the row is removed when it rings). fails counts wake-ups in a row that went
-- wrong; after a few the alarm pauses itself.
CREATE TABLE thread_alarms (
    thread_id      INTEGER PRIMARY KEY REFERENCES threads(id) ON DELETE CASCADE,
    wake_at        TEXT    NOT NULL,
    prompt         TEXT    NOT NULL,
    repeat_minutes INTEGER NOT NULL DEFAULT 0,
    set_by         TEXT    NOT NULL DEFAULT 'user' CHECK (set_by IN ('user', 'ai')),
    paused         INTEGER NOT NULL DEFAULT 0,
    fails          INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX thread_alarms_due ON thread_alarms(paused, wake_at);

-- Marks the chats this file creates, so later statements can find them. It is
-- dropped again at the end.
ALTER TABLE threads ADD COLUMN origin TEXT NOT NULL DEFAULT '';

-- ---------------------------------------------------------------------------
-- Memory belongs to a chat. group_id (0 = a person's own memory, otherwise a
-- group) becomes thread_id, and is always a real chat.

DROP TRIGGER threads_ad_group_memory;
ALTER TABLE memories RENAME COLUMN group_id TO thread_id;
ALTER TABLE memory_entities RENAME COLUMN group_id TO thread_id;
ALTER TABLE memory_relations RENAME COLUMN group_id TO thread_id;
DROP INDEX memories_group;
CREATE INDEX memories_thread ON memories(thread_id, id);
DROP INDEX memory_entities_group;
CREATE INDEX memory_entities_thread ON memory_entities(thread_id);

INSERT INTO threads(owner_user_id, title, model_id, kind, origin)
SELECT u.id, 'Earlier memory',
       (SELECT t.model_id FROM threads t
         WHERE t.owner_user_id = u.id AND t.kind = 'chat' AND t.model_id IS NOT NULL
         ORDER BY t.updated_at DESC, t.id DESC LIMIT 1),
       'chat', 'memory'
  FROM users u
 WHERE EXISTS (SELECT 1 FROM memories m WHERE m.user_id = u.id AND m.thread_id = 0)
    OR EXISTS (SELECT 1 FROM memory_entities e WHERE e.user_id = u.id AND e.thread_id = 0);

UPDATE memories SET thread_id =
       (SELECT t.id FROM threads t WHERE t.owner_user_id = memories.user_id AND t.origin = 'memory')
 WHERE thread_id = 0;
UPDATE memory_entities SET thread_id =
       (SELECT t.id FROM threads t WHERE t.owner_user_id = memory_entities.user_id AND t.origin = 'memory')
 WHERE thread_id = 0;
UPDATE memory_relations SET thread_id =
       (SELECT t.id FROM threads t WHERE t.owner_user_id = memory_relations.user_id AND t.origin = 'memory')
 WHERE thread_id = 0;

-- A chat's memory goes with the chat.
CREATE TRIGGER threads_ad_memory AFTER DELETE ON threads BEGIN
    DELETE FROM memories WHERE thread_id = old.id;
    DELETE FROM memory_entities WHERE thread_id = old.id;
END;

-- A chat that had the person's memory switched off stays closed: it does not
-- read other chats' memory either.
INSERT OR IGNORE INTO thread_tools_off(thread_id, key)
SELECT thread_id, 'chats' FROM thread_tools_off WHERE key = 'memory';

-- ---------------------------------------------------------------------------
-- Agents become normal chats. The name is the title, the job and its
-- adjustments are the chat's instructions, the scratchpad is the note, the
-- to-do list is the chat's tasks and the schedule is its alarm.

UPDATE threads SET
       title = (SELECT a.name FROM agents a WHERE a.thread_id = threads.id),
       instructions = (SELECT trim(a.instructions || char(10) || char(10) || a.notes, char(10) || ' ')
                         FROM agents a WHERE a.thread_id = threads.id),
       note = (SELECT a.memory FROM agents a WHERE a.thread_id = threads.id)
 WHERE id IN (SELECT thread_id FROM agents);

-- What an agent did so far was done without the chat's history, like a wake-up.
UPDATE runs SET kind = 'alarm' WHERE thread_id IN (SELECT thread_id FROM agents);

INSERT INTO thread_tasks(thread_id, title, notes, status, created_by, created_at, updated_at)
SELECT a.thread_id, k.title,
       trim(k.details || CASE WHEN k.result = '' THEN ''
                              WHEN k.status = 'failed' THEN char(10) || 'Failed: ' || k.result
                              ELSE char(10) || 'Result: ' || k.result END, char(10) || ' '),
       CASE k.status WHEN 'pending' THEN 'todo' WHEN 'in_progress' THEN 'doing' ELSE 'done' END,
       CASE k.created_by WHEN 'user' THEN 'user' ELSE 'ai' END,
       k.created_at, k.updated_at
  FROM agent_tasks k
  JOIN agents a ON a.id = k.agent_id
 WHERE k.status <> 'cancelled';

INSERT INTO thread_alarms(thread_id, wake_at, prompt, repeat_minutes, set_by, paused)
SELECT a.thread_id,
       COALESCE(a.next_run_at, datetime('now', '+' || a.schedule_minutes || ' minutes')),
       'Scheduled run. Work through your open tasks and your standing job.'
           || CASE WHEN a.only_with_tasks = 1 THEN ' If there is no open task, say so in one line and stop.' ELSE '' END,
       max(a.schedule_minutes, 5), 'user', CASE WHEN a.enabled = 1 THEN 0 ELSE 1 END
  FROM agents a
 WHERE a.schedule_minutes > 0;

-- A tool server can belong to one chat of any kind (until now: one group, or
-- one agent). The agent_id column stays, always NULL: SQLite cannot drop a
-- column that points at another table.
ALTER TABLE mcp_servers RENAME COLUMN group_id TO thread_id;
DROP INDEX mcp_servers_group;
CREATE INDEX mcp_servers_thread ON mcp_servers(thread_id);

-- The owner's servers an agent was not allowed to use are switched off for
-- its chat; the agent's own servers become the chat's own servers.
INSERT OR IGNORE INTO thread_tools_off(thread_id, key)
SELECT a.thread_id, 'mcp:' || s.id
  FROM agents a
  JOIN mcp_servers s ON s.user_id = a.user_id
 WHERE s.agent_id IS NULL AND s.thread_id IS NULL
   AND NOT EXISTS (SELECT 1 FROM agent_mcp am WHERE am.agent_id = a.id AND am.mcp_server_id = s.id);
UPDATE mcp_servers SET
       thread_id = (SELECT a.thread_id FROM agents a WHERE a.id = mcp_servers.agent_id),
       agent_id = NULL
 WHERE agent_id IS NOT NULL;

-- An agent only used what it was given.
INSERT OR IGNORE INTO thread_tools_off(thread_id, key) SELECT thread_id, 'feed' FROM agents WHERE feed_access = 'none';
INSERT OR IGNORE INTO thread_tools_off(thread_id, key) SELECT thread_id, 'chats' FROM agents WHERE use_memory = 0;
INSERT OR IGNORE INTO thread_tools_off(thread_id, key) SELECT thread_id, 'pictures' FROM agents;
DELETE FROM thread_tools_off WHERE key IN ('plan', 'agents');

-- Posts an agent wrote are posts from its chat.
UPDATE feed_posts SET
       created_by = 'ai',
       source_thread_id = COALESCE((SELECT a.thread_id FROM agents a WHERE a.id = feed_posts.agent_id), source_thread_id),
       agent_id = NULL
 WHERE created_by = 'agent' OR agent_id IS NOT NULL;

-- ---------------------------------------------------------------------------
-- The Plan Book. A project with tasks becomes a chat that holds them; a task
-- without a project goes to the chat it was made in, or to one chat that
-- collects the rest. Tasks in the bin are not kept.

INSERT INTO threads(owner_user_id, title, model_id, kind, note, origin)
SELECT p.user_id, p.name,
       (SELECT t.model_id FROM threads t
         WHERE t.owner_user_id = p.user_id AND t.kind = 'chat' AND t.model_id IS NOT NULL
         ORDER BY t.updated_at DESC, t.id DESC LIMIT 1),
       'chat', p.notes, 'plan:' || p.id
  FROM plan_projects p
 WHERE EXISTS (SELECT 1 FROM plan_tasks k WHERE k.project_id = p.id AND k.deleted_at IS NULL);

INSERT INTO threads(owner_user_id, title, model_id, kind, origin)
SELECT u.id, 'Tasks from the Plan Book',
       (SELECT t.model_id FROM threads t
         WHERE t.owner_user_id = u.id AND t.kind = 'chat' AND t.model_id IS NOT NULL
         ORDER BY t.updated_at DESC, t.id DESC LIMIT 1),
       'chat', 'plan'
  FROM users u
 WHERE EXISTS (SELECT 1 FROM plan_tasks k
                WHERE k.user_id = u.id AND k.project_id IS NULL AND k.deleted_at IS NULL
                  AND NOT EXISTS (SELECT 1 FROM threads t
                                   WHERE t.id = k.source_thread_id AND t.owner_user_id = k.user_id AND t.kind = 'chat'));

INSERT INTO thread_tasks(thread_id, title, notes, status, due_date, created_by, created_at, updated_at)
SELECT COALESCE(
           (SELECT t.id FROM threads t WHERE k.project_id IS NOT NULL AND t.origin = 'plan:' || k.project_id),
           (SELECT t.id FROM threads t
             WHERE k.project_id IS NULL AND t.id = k.source_thread_id AND t.owner_user_id = k.user_id AND t.kind = 'chat'),
           (SELECT t.id FROM threads t WHERE t.owner_user_id = k.user_id AND t.origin = 'plan')),
       k.title, k.notes, k.status, k.due_date,
       CASE k.created_by WHEN 'user' THEN 'user' ELSE 'ai' END,
       k.created_at, k.updated_at
  FROM plan_tasks k
 WHERE k.deleted_at IS NULL;

-- The chats made above belong to their owners like any other chat.
INSERT INTO thread_members(thread_id, user_id, role)
SELECT id, owner_user_id, 'owner' FROM threads WHERE origin <> '';

-- ---------------------------------------------------------------------------
-- What is left over. The agents table stays, empty: feed_posts.agent_id and
-- mcp_servers.agent_id point at it, and SQLite refuses to write to a table
-- whose parent is gone.

DROP TABLE agent_mcp;
DROP TABLE agent_tasks;
DROP TABLE agent_notes_log;
DROP TABLE thread_agents;
DROP TABLE store_agents;
DROP TABLE plan_log;
DROP TABLE plan_tasks;
DROP TABLE plan_projects;
DROP TABLE plan_settings;
DELETE FROM agents;

ALTER TABLE threads DROP COLUMN origin;
