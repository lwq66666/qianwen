ALTER TABLE agent_runs
  MODIFY COLUMN status ENUM('queued', 'running', 'succeeded', 'failed', 'cancelled') NOT NULL DEFAULT 'queued',
  ADD COLUMN cancel_requested_at DATETIME(3) NULL AFTER error_message;

