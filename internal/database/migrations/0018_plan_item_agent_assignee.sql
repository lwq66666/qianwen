ALTER TABLE task_plan_items
  ADD COLUMN assignee_agent_key VARCHAR(40) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER assignee_user_id;
