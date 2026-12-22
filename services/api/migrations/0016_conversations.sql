-- 不落库存储检索原文。只有明确确认的项目记录能被其他成员读取。
CREATE TABLE app.conversations (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
 author_id uuid NOT NULL REFERENCES app.users(id),
 audience text NOT NULL CHECK (audience IN ('personal','project','supplement')),
 question text NOT NULL,
 sources jsonb NOT NULL CHECK (jsonb_typeof(sources)='array' AND jsonb_array_length(sources) BETWEEN 1 AND 3),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX project_conversations ON app.conversations(project_id,audience,id DESC);
CREATE INDEX personal_conversations ON app.conversations(project_id,author_id,audience,id DESC);
