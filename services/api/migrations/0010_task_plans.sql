CREATE TABLE app.task_dependencies (
 project_id uuid NOT NULL,
 task_id bigint NOT NULL,
 prerequisite bigint NOT NULL,
 PRIMARY KEY (project_id,task_id,prerequisite),
 FOREIGN KEY (project_id,task_id) REFERENCES app.tasks(project_id,id) ON DELETE CASCADE,
 FOREIGN KEY (project_id,prerequisite) REFERENCES app.tasks(project_id,id),
 CHECK (task_id <> prerequisite)
);

CREATE TABLE app.task_plans (
 project_id uuid NOT NULL,
 code text NOT NULL,
 source_version bigint NOT NULL,
 root_id bigint NOT NULL,
 PRIMARY KEY (project_id,code,source_version),
 FOREIGN KEY (project_id,code) REFERENCES app.requirements(project_id,code),
 FOREIGN KEY (project_id,root_id) REFERENCES app.tasks(project_id,id)
);
