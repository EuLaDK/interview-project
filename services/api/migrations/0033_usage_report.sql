ALTER TABLE app.model_usage
 ADD COLUMN analysis_id bigint,
 ADD COLUMN attempt integer CHECK (attempt > 0),
 ADD FOREIGN KEY (project_id,analysis_id) REFERENCES app.analyses(project_id,id);
CREATE INDEX usage_by_report ON app.model_usage(project_id,analysis_id,id DESC) WHERE analysis_id IS NOT NULL;
