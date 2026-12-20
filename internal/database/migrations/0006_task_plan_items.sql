CREATE TABLE task_plan_items (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  plan_id BIGINT UNSIGNED NOT NULL,
  client_key VARCHAR(40) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  position INT UNSIGNED NOT NULL,
  title VARCHAR(80) NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  assignee_user_id BIGINT UNSIGNED NULL,
  due_date DATE NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_task_plan_items_key (plan_id, client_key),
  KEY idx_task_plan_items_order (plan_id, position),
  KEY idx_task_plan_items_assignee (assignee_user_id),
  CONSTRAINT fk_task_plan_items_plan FOREIGN KEY (plan_id) REFERENCES task_plans (id) ON DELETE CASCADE,
  CONSTRAINT fk_task_plan_items_assignee FOREIGN KEY (assignee_user_id) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

