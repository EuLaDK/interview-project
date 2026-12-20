-- 同一需求可有多项工作。保留原任务及其来源，新增独立编号、协作字段与版本锁。
ALTER TABLE app.tasks ADD COLUMN id bigint GENERATED ALWAYS AS IDENTITY,
    ADD COLUMN title text,
    ADD COLUMN priority text NOT NULL DEFAULT '中' CHECK (priority IN ('高','中','低')),
    ADD COLUMN assignee uuid REFERENCES app.users(id),
    ADD COLUMN due_date date,
    ADD COLUMN source_version bigint,
    ADD COLUMN version bigint NOT NULL DEFAULT 1;

UPDATE app.tasks t SET title=r.title,source_version=r.version FROM app.requirements r
WHERE r.project_id=t.project_id AND r.code=t.code;

ALTER TABLE app.tasks DROP CONSTRAINT tasks_pkey;
ALTER TABLE app.tasks ADD PRIMARY KEY(project_id,id), ALTER COLUMN code DROP NOT NULL, ALTER COLUMN title SET NOT NULL;
