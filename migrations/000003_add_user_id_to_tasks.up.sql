ALTER TABLE app.tasks
ADD COLUMN user_id BIGINT
REFERENCES app.users(id) ON DELETE CASCADE;


UPDATE app.tasks
SET user_id = 1
WHERE user_id IS NULL;

ALTER TABLE app.tasks
ALTER COLUMN user_id SET NOT NULL;

CREATE INDEX idx_tasks_user_id ON app.tasks(user_id);