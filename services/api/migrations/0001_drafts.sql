-- 创建 app schema
CREATE SCHEMA IF NOT EXISTS app;

-- 2. 项目表：app.projects
CREATE TABLE IF NOT EXISTS app.projects (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name                text NOT NULL,
    knowledge_revision  bigint NOT NULL DEFAULT 0,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    workspace_id        uuid NULL
);

-- 3. 当前需求表：app.requirements
CREATE TABLE IF NOT EXISTS app.requirements (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id              uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
    code                    text NOT NULL,
    title                   text NOT NULL,
    description             text NOT NULL DEFAULT '',
    acceptance_criteria     jsonb NOT NULL DEFAULT '[]'::jsonb,
    status                  text NOT NULL DEFAULT 'draft',
    version                 bigint NOT NULL DEFAULT 1,
    updated_at              timestamptz NOT NULL DEFAULT now(),

    -- 同一项目的需求编号不可重复
    CONSTRAINT uq_requirements_project_code UNIQUE (project_id, code),
    -- 保证版本号从1起、验收标准是JSON数组
    CONSTRAINT chk_requirements_version_positive CHECK (version >= 1),
    CONSTRAINT chk_requirements_ac_is_array CHECK (jsonb_typeof(acceptance_criteria) = 'array')
);

-- 4. 历史快照表：app.requirement_versions(只追加)
CREATE TABLE IF NOT EXISTS app.requirement_versions(
    requirement_id uuid NOT NULL REFERENCES app.requirements(id) ON DELETE CASCADE,
    version bigint NOT NULL,
    snapshot jsonb NOT NULL,
    edited_by uuid NULL, --本地单人阶段可先允许为空，接入用户体系后再改为NOT NULL / 加 FK
    recorded_at timestamptz NOT NULL DEFAULT now(),
    group_id uuid NULL, -- 审批后关联
    group_version bigint NULL, --审批后关联

    -- 复合主键：天然保证同一需求的版本号不可重复
    PRIMARY KEY (requirement_id, version),
    CONSTRAINT chk_req_versions_version_positive CHECK (version >= 1)
);

INSERT INTO app.projects (id, name) VALUES ('00000000-0000-0000-0000-000000000001', 'P-1') ON CONFLICT (id) DO NOTHING;