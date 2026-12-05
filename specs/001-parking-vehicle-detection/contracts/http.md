# HTTP Contract

All on `VD_HTTP_PORT`, plain HTTP.

## Health (no authentication)

`GET /healthz`

| Status | Body | Meaning |
|--------|------|---------|
| 200 | `ok` | The main loop made progress within the last 30 s |
| 503 | `stalled` | It did not |

Feed or broker outages and a missing model do not affect it. No other information is returned.

## Frontend (Basic authentication)

Without `VD_UI_PASSWORD`, every path below returns 404. State-changing requests are `POST` and
cross-origin requests are rejected.

| Method and path | Purpose |
|-----------------|---------|
| `GET /` | States, reasons for `unknown`, feed and broker status, current picture |
| `GET /snapshot.jpg` | Newest picture with spots outlined; 503 if the feed is lost |
| `POST /pictures` | Save the current picture |
| `GET /pictures` | List, filtered by unmarked or marked |
| `GET /pictures/{id}` | Marking page: both spots; keyboard shortcuts; next picture |
| `GET /pictures/{id}/image` | The JPEG |
| `POST /pictures/{id}/marks` | Set marks per vehicle |
| `POST /pictures/{id}/delete` | Delete |
| `GET /training` | Counts per mark and day/night, job status, models with metrics and missed targets |
| `POST /training` | Start training; 409 if one is running |
| `POST /models/{id}/activate` | Activate; 409 if the model misses the gates in force or does not match |

Identifiers are checked against the id format before any file access.
