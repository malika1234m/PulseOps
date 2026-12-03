CREATE TABLE IF NOT EXISTS users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 email text UNIQUE NOT NULL, password_hash text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS monitors (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
 name text NOT NULL, url text NOT NULL, method text NOT NULL CHECK(method IN ('GET','HEAD','POST','PUT','PATCH','DELETE','OPTIONS')),
 expected integer NOT NULL CHECK(expected BETWEEN 100 AND 599),
 interval_seconds integer NOT NULL CHECK(interval_seconds BETWEEN 15 AND 86400),
 timeout_seconds integer NOT NULL CHECK(timeout_seconds BETWEEN 1 AND 30),
 threshold integer NOT NULL CHECK(threshold BETWEEN 1 AND 10),
 paused boolean NOT NULL DEFAULT false,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','up','down')),
 failures integer NOT NULL DEFAULT 0, failure_since timestamptz,
 last_check timestamptz, next_check timestamptz NOT NULL DEFAULT now(), tls_expires timestamptz,
 revision bigint NOT NULL DEFAULT 1,
 UNIQUE(user_id,id)
);
CREATE INDEX IF NOT EXISTS monitors_due ON monitors(next_check) WHERE NOT paused;
CREATE TABLE IF NOT EXISTS results (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 monitor_id bigint NOT NULL REFERENCES monitors ON DELETE CASCADE,
 checked_at timestamptz NOT NULL, success boolean NOT NULL, status_code integer NOT NULL,
 latency_ms integer NOT NULL, error text NOT NULL
);
CREATE INDEX IF NOT EXISTS results_history ON results(monitor_id,checked_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS results_retention ON results(checked_at);
CREATE TABLE IF NOT EXISTS incidents (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 monitor_id bigint NOT NULL REFERENCES monitors ON DELETE CASCADE,
 started_at timestamptz NOT NULL, resolved_at timestamptz, reason text NOT NULL,
 CHECK(resolved_at IS NULL OR resolved_at >= started_at)
);
CREATE UNIQUE INDEX IF NOT EXISTS one_active_incident ON incidents(monitor_id) WHERE resolved_at IS NULL;
CREATE INDEX IF NOT EXISTS incidents_history ON incidents(monitor_id,started_at DESC);
CREATE TABLE IF NOT EXISTS notification_channels (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('email','discord')), destination text NOT NULL,
 downtime boolean NOT NULL DEFAULT true, recovery boolean NOT NULL DEFAULT true, ssl boolean NOT NULL DEFAULT true,
 UNIQUE(user_id,kind,destination)
);
CREATE TABLE IF NOT EXISTS notification_history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, channel_id bigint NOT NULL REFERENCES notification_channels ON DELETE CASCADE,
 monitor_id bigint NOT NULL REFERENCES monitors ON DELETE CASCADE,
 event_key text NOT NULL, message text NOT NULL, attempts integer NOT NULL DEFAULT 0,
 next_attempt timestamptz NOT NULL DEFAULT now(), sent_at timestamptz, last_error text NOT NULL DEFAULT '',
 UNIQUE(channel_id,monitor_id,event_key)
);
CREATE INDEX IF NOT EXISTS notifications_due ON notification_history(next_attempt) WHERE sent_at IS NULL AND attempts < 5;
CREATE TABLE IF NOT EXISTS status_pages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
 slug text UNIQUE NOT NULL, title text NOT NULL, description text NOT NULL, published boolean NOT NULL,
 UNIQUE(user_id,id)
);
CREATE TABLE IF NOT EXISTS status_page_monitors (
 user_id bigint NOT NULL, page_id bigint NOT NULL, monitor_id bigint NOT NULL,
 PRIMARY KEY(page_id,monitor_id),
 FOREIGN KEY(user_id,page_id) REFERENCES status_pages(user_id,id) ON DELETE CASCADE,
 FOREIGN KEY(user_id,monitor_id) REFERENCES monitors(user_id,id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS maintenance (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, page_id bigint NOT NULL REFERENCES status_pages ON DELETE CASCADE,
 title text NOT NULL, body text NOT NULL, starts_at timestamptz NOT NULL, ends_at timestamptz NOT NULL,
 CHECK(ends_at > starts_at)
);
