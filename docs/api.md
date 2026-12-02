# API

All JSON under `/api/v1`. Auth: session cookie (web), `Authorization: Bearer pmon_…` (personal token),
or a Pocket Core token. Shapes are in `web/src/lib/types.ts` (TypeScript) and `internal/collect/types.go` /
`internal/store/models.go` (Go).

Every server belongs to the person who added it. Others see it only when it is shared with them
(read-only, role `viewer`); anyone else's server id answers 404. Admins get no view of other people's servers.

## Auth & account (same as every Pocket app)

| Method | Path | |
|---|---|---|
| GET | `/auth/status` | `AuthStatus` |
| POST | `/auth/setup` | `{email,password,name}` first admin |
| POST | `/auth/login` / `/auth/logout` | |
| GET/PUT | `/auth/me` | `User`; PUT `{name,email,current_password,new_password}` |
| GET | `/auth/oidc/start` | Sign in with Pocket Core |
| GET | `/changes` | `{stamp}` bumps when servers, statuses or alerts change |
| GET/POST/PUT/DELETE | `/users`, `/users/{id}` | admin only |
| GET/POST/DELETE | `/tokens`, `/tokens/{id}` | personal tokens (`pmon_…`, shown once) |
| GET/PUT | `/settings` | `SettingsResponse`; PUT any `Settings` field (+ `notify_token`) |
| GET | `/settings/system` | version, uptime, counts, Core link |
| POST | `/notify/test` | sends a test notification |
| GET | `/people` | `Person[]` everyone on the box (share picker) |
| GET | `/backup` | admin, only while alone on the box |

## Servers

| Method | Path | |
|---|---|---|
| GET | `/servers` | `Server[]` mine + shared with me, each with `summary`, `spark`, `status` |
| POST | `/servers` | `{name, kind: agent\|glances, url, token?, username?, password?, color?, interval_s?}` → `Server` (default alert rules are added) |
| POST | `/servers/test` | same body → `{ok, hostname, platform, error}` (nothing stored) |
| GET | `/servers/{id}` | `Server` |
| PUT | `/servers/{id}` | partial: `name, kind, url, token, username, password, color, interval_s, enabled` (owner; `kind` switches between `agent` and `glances` and keeps the history) |
| DELETE | `/servers/{id}` | owner; history and alerts go with it |
| POST | `/servers/reorder` | `{ids: number[]}` |
| GET | `/servers/{id}/snapshot` | `Snapshot` latest full reading (404 `{"error":"no data yet"}` before the first) |
| GET | `/servers/{id}/live` | `{step_s, points: Point[]}` last 15 minutes at the collection interval (from memory) |
| GET | `/servers/{id}/history?range=1h\|6h\|24h\|7d\|30d\|90d` | `History` |
| GET | `/servers/{id}/logs?container=&tail=&since=` | `Logs` container logs, owner only (403 for viewers, 501 for Glances). `container` = name or id, '' = every running container merged by time; `tail` 1–5000 (500); `since` = the `t` of the last line you have → only newer lines (follow by polling) |
| GET | `/servers/{id}/shares` | `Share[]` (owner) |
| POST | `/servers/{id}/shares` | `{user_id}` or `{everyone:true}` → `Share` |
| DELETE | `/shares/{sid}` | owner |
| POST | `/servers/{id}/leave` | a viewer removes a shared server from their list |

`kind` = `local` (this box, made automatically for the owner, cannot be added by hand), `agent`
(another machine running `pocket-monitoring agent`, `url` like `http://10.0.0.5:8193`, `token` = its
AGENT_TOKEN) or `glances` (a Glances 4 web server, `url` like `http://10.0.0.5:61208`, optional
`username`/`password`).

## Drives (SMART)

| Method | Path | |
|---|---|---|
| GET | `/drives` | `DriveView[]` every drive of the servers I can see |
| GET | `/servers/{id}/drives` | `DriveView[]` of one server |
| GET | `/servers/{id}/drives/{key}?days=7\|30\|90\|365\|all` | `{drive: DriveView, history: DrivePoint[]}` (hourly, older than 90 days one a day) |
| DELETE | `/servers/{id}/drives/{key}` | owner: forget a drive and its history (it comes back if still there) |
| POST | `/drives/import/scrutiny` | `{url}` → `{points, drives: [{drive, server, points, matched}]}`: Scrutiny's history, matched by serial number to drives already seen |

`DriveView` = `{server_id, server_name, server_color, role, drive, first_seen, last_seen, missing}`;
`drive` is the latest reading (`key` = cleaned-up serial number, `status` = `passed`/`warning`/`failed`
with `problems` and `warnings` in words, temperature and its limit, power-on hours, wear, spare, bad
sector counts, every attribute with its raw value, the self-test log). `missing` = the server's last
check didn't find it. The snapshot carries the same readings as `drives` with `drives_at`.

## Alerts

| Method | Path | |
|---|---|---|
| GET | `/rules?server_id=` | `Rule[]` of my servers (owner only) |
| POST | `/rules` | `{server_id, metric, target, threshold, for_s, severity, enabled}` |
| PUT | `/rules/{id}` | partial |
| DELETE | `/rules/{id}` | |
| GET | `/alerts?state=active\|all&server_id=&limit=` | `Alert[]` newest first, of servers I can see |

Metrics and what `threshold` means:

| metric | threshold | target |
|---|---|---|
| cpu | percent | – |
| mem | percent | – |
| swap | percent | – |
| load | load1 per thread (1.0 = every thread busy) | – |
| disk | percent used | mount point or '' for any |
| temp | °C | sensor key or '' for any |
| offline | – (fires when no reading for `for_s`) | – |
| container | – (fires when a container is unhealthy, or was running and stopped) | container name or '' for any |
| raid | – (fires when an array is degraded) | – |
| job | – (fires when a scheduled job failed, is stuck, missed its run or isn't scheduled; mute per job) | the timer, or '' when the jobs can't be read |
| speedtest | – (fires when the last `for_s` speed tests failed) | – |
| speed_down / speed_up | Mbps (fires when the last `for_s` successful tests were all under it) | – |
| speed_ping | ms (fires when the last `for_s` successful tests were all over it) | – |
| drive | – (fires when a drive's SMART says it's failing, or it stopped answering for an hour) | drive key or '' for any |
| drive_errors | count of reallocated + pending + uncorrectable sectors (NVMe: media errors) allowed | drive key or '' |
| drive_wear | percent of the rated write endurance used | drive key or '' |
| drive_temp | °C, or 0 for each drive's own limit (NVMe warning temperature, 55 for HDDs, 70 for SATA SSDs) | drive key or '' |

For the speed metrics `for_s` is a number of tests in a row (1–10), not seconds.

## Internet speed tests

Only the server of kind `local` (the machine the app runs on) runs tests. Speeds are Mbps, times ms,
`t` unix seconds; a measurement that wasn't made is `null`.

| Method | Path | |
|---|---|---|
| GET | `/servers/{id}/speedtest` | `{available, reason, owner, settings, count, latest, live, next_at, recheck_at, put_off, busy_mbps}` |
| GET | `/servers/{id}/speedtest/results?range=24h\|7d\|30d\|90d\|1y&from=&limit=` | `SpeedTest[]` oldest first: `ok`, `error`, `trigger` (`schedule`, `manual`, `recheck`, `import`), `down_mbps`, `up_mbps`, `ping_ms`, `jitter_ms`, `loss_pct`, `down_latency_ms`, `up_latency_ms`, bytes, `isp`, `external_ip`, `test_server`, `result_url`, `busy_mbps`, `note` |
| GET | `/servers/{id}/speedtest/live` | `{live}`: the running test's `phase`, `progress`, `mbps`, `ping_ms`, `server`, `curve`, or `null` |
| POST | `/servers/{id}/speedtest/run` | owner only: `{test_server_id?}` → 202; 409 while another test runs |
| POST | `/servers/{id}/speedtest/cancel` | owner only |
| PUT | `/servers/{id}/speedtest/settings` | owner only: `{enabled, every_min (15…1440), offset_min, test_server_id, test_server, plan_down, plan_up, min_down, min_up, max_ping, busy_mbps, keep_days}` |
| GET | `/servers/{id}/speedtest/test-servers` | nearby Ookla servers `[{id, name, location, country, host}]` (cached an hour; `?fresh=1`) |
| PUT / DELETE | `/servers/{id}/speedtest/results/{rid}` | owner only: `{note}` / remove a test |
| GET | `/servers/{id}/speedtest/export.csv` | every test as CSV |
| POST | `/servers/{id}/speedtest/import` | owner only: multipart `file` = Speedtest Tracker's `database.sqlite` → `{added, skipped, failed}` (safe to repeat) |

Every finished test publishes the Core event `monitoring.speedtest`; `/metrics` has
`pocket_monitoring_speedtest_{download_mbps,upload_mbps,ping_ms,jitter_ms,timestamp_seconds}`.

## Scheduled jobs

| Method | Path | |
|---|---|---|
| GET | `/servers/{id}/jobs` | `{available, reason, error, checked_at, owner, host, jobs: Job[], groups}`; `Job` = the timer and service state, `schedule`, `next`, `status` (`ok`, `running`, `paused`, `failed`, `stuck`, `overdue`, `unscheduled`), `problem`, `week` stats, `last_run`, `last_kept`, and the person's `label`, `group`, `notes`, `muted` |
| GET | `/servers/{id}/jobs/runs?unit=&failed=1&busy=1&before=&limit=` | kept runs newest first; without `unit` only runs that failed or wrote something |
| GET | `/servers/{id}/jobs/days?unit=&days=30` | `[{day, runs, failed, busy}]` |
| GET | `/servers/{id}/jobs/log?unit=&invocation=&tail=` | owner only: `{lines: [{t, p, m, i, sys}]}` from the journal |
| POST | `/servers/{id}/jobs/action` | owner only: `{unit, action: run\|pause\|resume}` |
| PUT | `/servers/{id}/jobs/settings` | owner only: `{unit, label?, group?, notes?, muted?}` |

## Pocket Search, Pocket Day and Pocket Hub

Monitoring answers three of the routes every Pocket app can offer (`docs/capabilities.md` in Pocket Core), so Pocket Search, Pocket Day and Pocket Hub find it on their own. Each has its own link scope that opens that one route and nothing else; a signed-in person or a personal token can call them too. All three only read what the app has already measured and stored: none of them runs an uptime check or reads a server. A person sees what `GET /servers` and `GET /alerts` show them: their own servers and the ones shared with them. Addresses (`url`) are paths in the app.

| Route | Scope | What |
|---|---|---|
| `GET /pocket/search?q&limit` | `pocket:search` | `{items}`: uptime checks by name, group or address, and servers by name, a name match first. A check has `id` `monitor:12`, `kind` monitor, `snippet` "up · 120 ms · 99.95% this month" (down, retrying, paused, not checked yet; the uptime counts from the first of the month), `date` (when it last went up or down) and `url` `/server/{id}?tab=uptime&check={check}`. A server has `id` `server:3`, `kind` server, `snippet` "online · CPU 12% · memory 40% · disk 61%" or "offline", `url` `/server/{id}`. A `q` without a letter or a digit finds nothing |
| `GET /pocket/day/{date}` | `pocket:day` | `{date, summary, items, metrics}`, empty on a day when nothing went wrong (`?tz=` for the person's time zone, else the box's). Outages (`kind` outage): an uptime check from going down to coming back ("Jellyfin down"), a server that stopped answering ("NAS offline"), with `time`, `end` and `minutes` for their part of the day (one over midnight counts on both days, `sub` says since or until when, or "still going on"). Alerts (`kind` alert) that began that day: a disk filling up, a hot sensor, a failing drive, a certificate running out, with the server in `sub`. `summary` is "1 outage: Jellyfin down 12 min" or "2 outages: Jellyfin down 12 min, NAS offline 3 min; 1 alert". `metrics`: the minutes of outages |
| `GET /pocket/widget` | `pocket:widget` | `{line, metrics, items, url}`: what is down now first (a server not answering, an uptime check failing, with since when and why), then the open warnings, the worst first. `line` is "All 42 services up", "2 services down, 1 server offline, 1 warning". `metrics`: CPU, memory, the fullest disk and the hottest sensor from the last reading of the box (the server the app runs on, else the first one that answers) |

There is no `POST /pocket/capture`: an uptime check needs a kind and a target, so a quick line cannot become one.

## Box-wide uptime for admins (Pocket Insights)

`GET /pocket/homelab?since=YYYY-MM-DD` answers the server-wide read for admins (`docs/homelab.md` in Pocket Core). Its link scope `homelab:admin-read` is admin-only (Core issues the `pcx_` token only to an admin) and opens this one route and nothing else; no other scope (`monitoring:read`, `pocket:*`) reaches it. The app checks too: it answers only when the introspection's `user.role` is `admin`, else `403 {"error": "admins only"}`. A signed-in admin of Monitoring (session or API token) may call it as well; a member gets 403.

`since` defaults to 90 days back and goes back at most 400 days (an older date is moved up to that); a date that does not parse or lies in the future is `400`. The answer is `{schema_version: "1", app: "monitoring", complete, since, until, generated_at, metrics, days, events}` and covers **every uptime check on the box**, whoever owns it:

| | |
|---|---|
| `metrics` | `checked_min` (minutes an uptime check measured), `down_min` (minutes it was down) |
| `days` | `[{day, target, name, metric, value}]`, one row per UTC day, check and metric with a non-zero value. `checked_min` comes from the daily tally (kept 400 days): results that day times the check's interval (its retry interval for results that were down), at most 1,440; the tally is kept per day of the box's time zone and its date is used as the UTC day. `down_min` comes from the check's goings down and comings back, split at UTC midnight (an outage still going on counts until now); `checked_min` is never below it |
| `events` | `[{at, target, name, kind: "outage", value, detail, url}]`, newest first, at most 2,000 (`complete` is false when cut): `at` when the check went down, `value` its minutes, `detail` "down 14 min" (", still down"), `url` the check in the app (`BASE_URL` + `/server/{id}?tab=uptime&check={check}`) |

`name` is the check's name; `target` the Pocket app it is about when the app can tell, else `""`: the name names one ("Pocket Money", "Pocket Money (API)", "pocket-money" → `money`), or the check reaches the app's own host (`money.example.org` → `money` when Pocket Money's address is on `money.example.org`; a check of another service on `home.example.org` is not taken for Pocket Home when that lives elsewhere). Only apps registered with Pocket Core count. Nothing else leaves: no check address, keyword, notes, group, error message, server or owner.

## Core events

With Pocket Core linked, these are published (subject `server:<id>` unless noted), each with
`server_id`, `server` and `user_email` = the server's owner:

| Topic | When | Extra payload |
|---|---|---|
| `monitoring.alert` / `monitoring.resolved` | an alert opens / clears | `alert_id`, `metric`, `target`, `message` (+ `severity`, `value`) |
| `monitoring.server_added` / `monitoring.server_removed` | a server is added / removed | `kind` |
| `monitoring.speedtest` | a speed test finishes | the result |
| `monitoring.cert_changed` | an https uptime check's certificate end date is first known or changes (renewal); once per new date. Subject `check:<id>` | `check_id`, `name`, `target`, `host`, `cert_expires` (unix s), `expires_on` (`YYYY-MM-DD`, app timezone) |

## Agent (on the monitored machine)

`GET /agent/v1/snapshot` with `Authorization: Bearer <AGENT_TOKEN>` → `Snapshot`.
`GET /agent/v1/logs?container=&tail=&since=` (same token) → `Logs`.
`GET /agent/v1/jobs?since=<unix ms>` → `{host, now, jobs, runs}` (runs that ended after `since`; default the last day).
`GET /agent/v1/jobs/log?unit=&invocation=&tail=` → `{lines}`; `POST /agent/v1/jobs/action?unit=&action=run|pause|resume`.
`pocket-monitoring jobs-agent` serves only these three.
`GET /healthz` → `{status, version}`.
