# HTTP API

PulseOps returns JSON and uses HTTP status codes to report errors. Errors follow the shape `{"error":"message"}` and successful deletions and password updates return 204. Send `Content-Type: application/json` when a route takes a body.

Authentication endpoints set the `pulse_session` HttpOnly cookie. Protected endpoints accept the session cookie or the same JWT in an `Authorization: Bearer` header for trusted clients. The application serves its UI and API on the same origin and supplies no cross-origin sharing headers.

| Method | Route | Request or result |
| --- | --- | --- |
| GET | `/healthz` | Process health |
| GET | `/readyz` | PostgreSQL readiness |
| GET | `/metrics` | Prometheus check attempts, failures, worker count |
| POST | `/api/register` | Email and password. Returns account ID and sets cookie. |
| POST | `/api/login` | Email and password. Returns account ID and sets cookie. |
| POST | `/api/logout` | Clears the browser session cookie. |
| GET | `/api/me` | Account ID, email, creation time |
| PUT | `/api/me/password` | `current` and new `password` |
| GET | `/api/overview` | Totals, 24-hour aggregates, hourly series and latest checks |
| GET, POST | `/api/monitors` | List monitors or create a monitor |
| GET, PUT, DELETE | `/api/monitors/{id}` | Details, full configuration replacement, deletion |
| GET | `/api/incidents` | Latest 100 incidents and durations |
| GET, POST | `/api/channels` | List or create email and Discord destinations |
| PUT, DELETE | `/api/channels/{id}` | Update preferences or remove a channel |
| GET, POST | `/api/status-pages` | List or create pages |
| PUT, DELETE | `/api/status-pages/{id}` | Replace page configuration or delete page |
| POST | `/api/status-pages/{id}/maintenance` | Schedule maintenance |
| DELETE | `/api/status-pages/{id}/maintenance/{announcement}` | Delete maintenance announcement |
| GET | `/api/public/{slug}` | Public data for a published page |
| GET | `/api/events` | Account-scoped SSE updates |

Health and metrics are available on the backend listener. The frontend Nginx proxy exposes only `/api/` routes.

### Monitor request

```json
{
  "name": "Production API",
  "url": "https://api.example.com/health",
  "method": "GET",
  "expected": 200,
  "interval_seconds": 60,
  "timeout_seconds": 10,
  "threshold": 2,
  "paused": false
}
```

Sites support HTTP and HTTPS on their default ports. Timeout must be within the configured interval, which has a 15-second minimum. Only the final response status after up to five requests is evaluated. Results report 0 for HTTP status when no response was accepted. Changes invalidate in-flight work based on the monitor revision.

### Notification and status requests

- A channel takes `kind` (`email` or `discord`), `destination`, and booleans `downtime`, `recovery`, and `ssl`. Updates change the three booleans. To replace a destination, add a new channel and remove the old one.
- A status page takes `slug`, `title`, `description`, `published`, and `monitor_ids` (an array of IDs owned by the caller).
- Maintenance takes `title`, `body`, `starts_at`, and `ends_at`. Submit RFC 3339 timestamps.

### Live updates

The event stream sends `event: changed` with an empty JSON object after a relevant update and on connection. Clients re-fetch the REST data they display. Heartbeats are sent every 20 seconds. The stream reconnects periodically and the HTTP layer revalidates authentication on reconnect. A client never receives another account’s notifications on its event stream.
