-- 同一对版本驳回后允许带新依据再提。独立编号保证旧页面的操作不会命中后来重提的记录。
ALTER TABLE app.relations
    DROP CONSTRAINT relations_pkey,
    DROP CONSTRAINT relations_origin_check,
    ADD COLUMN id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ADD COLUMN proposed_by uuid REFERENCES app.users(id),
    ADD COLUMN confirmed_by uuid REFERENCES app.users(id),
    ADD COLUMN closed_by uuid REFERENCES app.users(id),
    ADD COLUMN close_reason text NOT NULL DEFAULT '',
    ADD COLUMN proposed_at timestamptz,
    ADD CHECK (origin IN ('REFERENCE','EXAMPLE','REVIEW','MANUAL')),
    ADD CHECK (origin<>'MANUAL' OR (proposed_by IS NOT NULL AND proposed_at IS NOT NULL
      AND (NOT confirmed OR confirmed_by IS NOT NULL)));

CREATE UNIQUE INDEX relations_active_pair
    ON app.relations(project_id,source,source_version,target,target_version,kind)
    WHERE valid_until IS NULL;

-- 历史视图也查已关闭的出边，不能只依靠上面的部分索引。
CREATE INDEX relations_outgoing ON app.relations(project_id,source,source_version);
