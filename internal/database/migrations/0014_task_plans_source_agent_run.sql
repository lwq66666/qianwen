ALTER TABLE task_plans
  ADD COLUMN source_agent_run_id BIGINT UNSIGNED NULL AFTER confirmed_at,
  ADD KEY idx_task_plans_source_agent_run (source_agent_run_id),
  ADD CONSTRAINT fk_task_plans_source_agent_run FOREIGN KEY (source_agent_run_id) REFERENCES agent_runs (id) ON DELETE SET NULL;

