ALTER TABLE app.model_reservations
 ADD COLUMN analysis_id bigint,
 ADD COLUMN attempt integer CHECK(attempt>0),
 ADD FOREIGN KEY(project_id,analysis_id) REFERENCES app.analyses(project_id,id),
 ADD CHECK((analysis_id IS NULL)=(attempt IS NULL));
CREATE UNIQUE INDEX billed_analysis ON app.model_reservations(project_id,analysis_id)
 WHERE analysis_id IS NOT NULL;
