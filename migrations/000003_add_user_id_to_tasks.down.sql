DROP INDEX IF EXISTS app.idx_tasks_user_id;

ALTER TABLE app.tasks
DROP COLUMN user_id;