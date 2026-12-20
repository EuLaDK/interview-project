-- 一次分析对应一份带版本的报告，问题、引用和执行组保存在同一份预览里。
CREATE TABLE IF NOT EXISTS app.analyses (
    project_id uuid NOT NULL REFERENCES app.projects(id),
    id bigint GENERATED ALWAYS AS IDENTITY,
    report jsonb NOT NULL,
    PRIMARY KEY (project_id, id)
);

-- 同一个请求编号只能成功一次，同一个分析也只能发布一次。
CREATE TABLE IF NOT EXISTS app.approvals (
    project_id uuid NOT NULL,
    analysis_id bigint NOT NULL,
    request_key text NOT NULL,
    group_version bigint NOT NULL,
    receipt jsonb NOT NULL,
    PRIMARY KEY (project_id, request_key),
    UNIQUE (project_id, analysis_id),
    FOREIGN KEY (project_id, analysis_id) REFERENCES app.analyses(project_id, id)
);

CREATE TABLE IF NOT EXISTS app.tasks (
    project_id uuid NOT NULL,
    code text NOT NULL,
    status text NOT NULL CHECK (status IN ('待处理','进行中','已完成')),
    PRIMARY KEY (project_id, code),
    FOREIGN KEY (project_id, code) REFERENCES app.requirements(project_id, code)
);

-- 仅初始化本地 P-1。再次执行迁移不会把已发布的需求改回示例内容。
WITH seeded AS (
    INSERT INTO app.requirements(project_id, code, title, description, version, status, acceptance_criteria)
    SELECT '00000000-0000-0000-0000-000000000001'::uuid, code, title, description, version, 'CONFIRMED', criteria::jsonb
    FROM (VALUES
        ('REQ-008','邀请链接有效期','新发邀请链接有效期为 7 天。',3,'["过期后访问链接无法加入团队。"]'),
        ('REQ-012','邀请邮件模板','邀请邮件提示：此链接 7 天内有效。',1,'[]'),
        ('REQ-015','未接受邀请自动重发','首次发送 48 小时后，向尚未接受邀请的用户重发原链接。',1,'[]'),
        ('REQ-018','管理员重新邀请','首次发送 72 小时后管理员可重新发送邀请。',1,'[]'),
        ('REQ-022','项目周报','每 7 天发送项目报表。',1,'[]')
    ) AS sample(code,title,description,version,criteria)
    ON CONFLICT (project_id, code) DO NOTHING RETURNING *
)
INSERT INTO app.requirement_versions(requirement_id, version, snapshot)
SELECT id, version, to_jsonb(seeded) - 'id' - 'project_id' - 'updated_at' FROM seeded;

-- 用序列发号，并发创建时不会因同时读到相同的记录数而冲突。
CREATE SEQUENCE IF NOT EXISTS app.draft_code START 23;
