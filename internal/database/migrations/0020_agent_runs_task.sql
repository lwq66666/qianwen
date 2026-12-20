ALTER TABLE agent_runs
  ADD COLUMN task_id BIGINT UNSIGNED NULL AFTER project_id,
  ADD KEY idx_agent_runs_task (task_id, status),
  ADD CONSTRAINT fk_agent_runs_task FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE SET NULL;

