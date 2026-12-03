CREATE TABLE sessions (
 id text PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
 expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);

ALTER TABLE notification_history ADD COLUMN created_at timestamptz;
ALTER TABLE notification_history ALTER COLUMN created_at SET DEFAULT now();
