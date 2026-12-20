CREATE TABLE messages (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT UNSIGNED NOT NULL,
  author_kind ENUM('human', 'agent') NOT NULL,
  author_user_id BIGINT UNSIGNED NULL,
  author_name VARCHAR(60) NOT NULL,
  agent_key VARCHAR(40) CHARACTER SET ascii COLLATE ascii_bin NULL,
  agent_run_id BIGINT UNSIGNED NULL,
  body VARCHAR(2000) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_messages_project (project_id, id),
  KEY idx_messages_agent_run (agent_run_id),
  CONSTRAINT fk_messages_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE,
  CONSTRAINT fk_messages_author FOREIGN KEY (author_user_id) REFERENCES users (id) ON DELETE SET NULL,
  CONSTRAINT fk_messages_agent_run FOREIGN KEY (agent_run_id) REFERENCES agent_runs (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

