-- 仅保存调用计量。私人讨论、输入原文、响应和外部错误详情都不进入用量表。
CREATE TABLE app.model_usage (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
    task text NOT NULL CHECK (task IN ('analyze','search','selection','index','planning','interview/guide','acceptance/summary')),
    model text NOT NULL,
    payer text NOT NULL,
    cost_micros bigint NOT NULL CHECK (cost_micros >= 0),
    duration_ms bigint NOT NULL CHECK (duration_ms >= 0),
    outcome text NOT NULL CHECK (outcome IN ('OK','TIMEOUT','CANCELLED','UNAVAILABLE','REJECTED','INVALID_RESPONSE')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX usage_by_month ON app.model_usage(project_id,created_at);
