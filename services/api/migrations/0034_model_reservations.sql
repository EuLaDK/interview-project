CREATE TABLE app.model_reservations (
 project_id uuid NOT NULL,
 request_id text NOT NULL CHECK (char_length(request_id) BETWEEN 1 AND 128),
 month date NOT NULL,
 task text NOT NULL CHECK (task IN ('analyze','search','selection','index','planning','interview/guide','acceptance/summary')),
 model text NOT NULL,
 payer text NOT NULL,
 ceiling_micros bigint NOT NULL CHECK(ceiling_micros>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 state text NOT NULL DEFAULT 'HELD' CHECK(state IN ('HELD','SETTLED','RELEASED')),
 usage_id bigint UNIQUE REFERENCES app.model_usage(id),
 PRIMARY KEY(project_id,request_id),
 FOREIGN KEY(project_id,month) REFERENCES app.monthly_budgets(project_id,month) ON DELETE CASCADE,
 CHECK ((state='SETTLED')=(usage_id IS NOT NULL))
);
CREATE INDEX held_by_month ON app.model_reservations(project_id,month) WHERE state='HELD';
