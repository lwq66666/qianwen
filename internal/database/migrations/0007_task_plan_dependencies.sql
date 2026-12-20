CREATE TABLE task_plan_dependencies (
  plan_id BIGINT UNSIGNED NOT NULL,
  item_id BIGINT UNSIGNED NOT NULL,
  depends_on_item_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (item_id, depends_on_item_id),
  KEY idx_task_plan_dependencies_plan (plan_id),
  KEY idx_task_plan_dependencies_on (depends_on_item_id),
  CONSTRAINT fk_task_plan_dependencies_item FOREIGN KEY (item_id) REFERENCES task_plan_items (id) ON DELETE CASCADE,
  CONSTRAINT fk_task_plan_dependencies_on FOREIGN KEY (depends_on_item_id) REFERENCES task_plan_items (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

