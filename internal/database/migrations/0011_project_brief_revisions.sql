CREATE TABLE project_brief_revisions (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT UNSIGNED NOT NULL,
  version INT UNSIGNED NOT NULL,
  goal VARCHAR(500) NOT NULL,
  deliverables VARCHAR(500) NOT NULL DEFAULT '',
  focus_areas VARCHAR(500) NOT NULL DEFAULT '',
  constraint_notes VARCHAR(500) NOT NULL DEFAULT '',
  due_date DATE NULL,
  created_by BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_project_brief_project_version (project_id, version),
  KEY idx_project_brief_project (project_id, id),
  CONSTRAINT fk_project_brief_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
  CONSTRAINT fk_project_brief_created_by FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

