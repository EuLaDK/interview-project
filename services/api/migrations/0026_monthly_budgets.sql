-- 配额按月独立保存。金额使用整数分，避免浮点数比较影响边界预警。
CREATE TABLE app.monthly_budgets (
    project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
    month date NOT NULL CHECK (extract(day FROM month)=1),
    limit_cents integer NOT NULL CHECK (limit_cents >= 0),
    warn_percent smallint NOT NULL CHECK (warn_percent BETWEEN 1 AND 100),
    version bigint NOT NULL CHECK (version>0),
    updated_by uuid NOT NULL REFERENCES app.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(project_id,month)
);
