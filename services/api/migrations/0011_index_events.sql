-- 正式发布和事件同事务提交。事件不复制正文，消费时再取当前已发布版。
CREATE TABLE app.outbox (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
 code text NOT NULL,
 version bigint NOT NULL,
 kind text NOT NULL DEFAULT 'requirement.published',
 attempts integer NOT NULL DEFAULT 0,
 next_attempt timestamptz NOT NULL DEFAULT now(),
 lease_until timestamptz,
 sent_at timestamptz,
 UNIQUE (project_id,code,version,kind)
);
CREATE INDEX pending_outbox ON app.outbox(next_attempt,id) WHERE sent_at IS NULL;
CREATE TABLE app.index_progress (
 project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
 code text NOT NULL,
 version bigint NOT NULL,
 PRIMARY KEY(project_id,code)
);

CREATE SCHEMA IF NOT EXISTS ai;
CREATE TABLE ai.index_heads (
 project_id uuid NOT NULL,
 code text NOT NULL,
 version bigint NOT NULL,
 fingerprint text NOT NULL,
 terms jsonb NOT NULL,
 deleted boolean NOT NULL,
 PRIMARY KEY(project_id,code)
);
CREATE TABLE ai.processed_events (
 consumer text NOT NULL,
 event_id uuid NOT NULL,
 processed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(consumer,event_id)
);

-- 旧项目也能直接建立索引，草稿和私人访谈不进入事件流。
INSERT INTO app.outbox(project_id,code,version)
 SELECT project_id,code,version FROM app.requirements WHERE status='CONFIRMED';
