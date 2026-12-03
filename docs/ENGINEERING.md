# Engineering notes

## Scheduling and availability

`Engine.Run` polls due rows every second and admits work to a queue with capacity equal to the worker count. One monitor ID can be queued or running at a time. Workers finish persistence before they remove the ID from the active map. A failed transient GET or HEAD can use two retries after 250 ms and 500 ms. The timeout applies to each attempt. Other configured methods execute once per scheduled check. Scheduling resumes from check completion.

A monitor is pending until it passes or reaches its consecutive failure threshold. Downtime starts at the first failed scheduled check in the sequence. The next success resolves the open incident. PostgreSQL enforces one open incident per monitor. Each check sample contributes equally to uptime, so a more frequently checked service contributes more samples to the workspace total. Average response time includes successful samples. Unobserved periods have no uptime samples. Dashboard graphs use 24 hours of hourly buckets and the public status page uses up to 30 days of UTC days.

Certificate expiry comes from the verified final HTTPS response. Alerts are generated within 14 days of expiration and deduplicated by certificate expiry timestamp, monitor, and channel.

## Notification delivery

The worker transaction writes outbox rows for configured recipients. A single dispatcher retries failed deliveries with exponential backoff up to five attempts. The unique event key prevents duplicate queue entries. A remote delivery can still duplicate when delivery succeeds but the application cannot record that success. Email requires a STARTTLS relay and Discord requires an HTTPS Discord webhook. The Notifications page shows queued, retrying, delivered, and failed alerts across the account. Webhook URLs are masked in API output and should be treated as secrets in database backups.

## Security and scaling

The dialer uses a direct connection to the validated IP and preserves the original HTTP Host and TLS name. Re-resolution on redirects, a public-address policy, TLS validation, and a port allowlist limit server-side request forgery. User-supplied outbound targets remain sensitive. In production, enforce an independent network egress policy and deny instance metadata at the infrastructure layer.

Nginx serves the SPA and API on one origin. The cookie uses SameSite Strict, HttpOnly, and Secure behind HTTPS. Authentication endpoints have in-memory limits by peer and globally. Deployments behind a common reverse proxy share the peer quota. Configure a per-client edge quota if several users share a deployment. A JWT identifies a PostgreSQL session. Logout revokes that session. Changing a password invalidates all old sessions and issues a replacement to the requesting browser. Deployment of migration 002 requires users with earlier cookies to sign in again.

The PostgreSQL advisory lock protects the scheduler and dispatcher in a single active server design. This is not a horizontal failover protocol. A distributed deployment would use expiring leases with fencing, a shared event bus, and workers on an isolated egress network. At scale, replace batched retention deletes with partition expiration and materialize rollups for dashboards.

## Reproducing tests

The checker tests inject a test-only transport to use local healthy, slow, and failing endpoints. Production uses the real guarded dialer. The API and repository tests use an isolated schema in PostgreSQL. The Playwright test uses a real application and PostgreSQL to check that live monitoring updates the dashboard without a page reload. See the [README](../README.md) for commands.
