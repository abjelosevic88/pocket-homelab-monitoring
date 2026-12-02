<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Pocket Monitoring</h1>
<p align="center">Watch your server and every other machine you own: CPU, memory, swap, load, network, disks, file systems, temperatures, processes and containers — live, as history, and with alerts on your phone when something runs hot, fills up, crashes or goes offline.<br>One Go binary, one SQLite file, one volume.</p>
<p align="center">
  <a href="https://github.com/abjelosevic88/pocket-homelab-monitoring/actions"><img src="https://github.com/abjelosevic88/pocket-homelab-monitoring/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/abjelosevic88/pocket-homelab-monitoring/pkgs/container/pocket-homelab-monitoring"><img src="https://img.shields.io/badge/ghcr.io-amd64%20%7C%20arm64-blue" alt="image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT"></a>
</p>

---

Pocket Monitoring is Glances with a memory and a household. It reads the box it runs on straight from
`/proc`, `/sys` and the Docker socket, keeps a minute-by-minute history for a week and quarter-hour
averages for a year, and pulls in your other machines through a tiny agent (the same binary) or any
Glances server you already have. Everyone on the box has their own servers and alert rules; share a
server with someone and they see it read-only.

<p align="center"><img src="docs/screenshots/server.png" width="900" alt="A server: headline tiles, CPU, memory, network, disk, temperature and load history"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/overview.png" alt="Overview of every server with meters and a CPU sparkline"></td>
    <td width="50%"><img src="docs/screenshots/live.png" alt="Live view refreshed every five seconds"></td>
  </tr>
  <tr>
    <td align="center"><sub>Every server at a glance: CPU, memory, fullest disk, hottest sensor.</sub></td>
    <td align="center"><sub>Live: the last 15 minutes, a reading every 5 seconds.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/alerts.png" alt="Active and past alerts"></td>
    <td width="50%"><img src="docs/screenshots/rules.png" alt="Alert rules for a server"></td>
  </tr>
  <tr>
    <td align="center"><sub>Alerts open when a rule holds long enough and close on their own.</sub></td>
    <td align="center"><sub>Rules per server: limits, how long, warning or critical.</sub></td>
  </tr>
</table>

<p align="center"><img src="docs/screenshots/internet.png" width="900" alt="Internet speed tests: the newest result against the plan, speed and latency history, how often it met the minimums and when in the week it's slowest"></p>

<p align="center"><img src="docs/screenshots/mobile.png" width="260" alt="A server on a phone"></p>

Screenshots: this box with a day of demo history (`DEMO_DATA=true`), an agent and an unreachable one.

## What it shows

- **Quick look:** CPU, memory, swap, load (and per thread), the hottest sensor, uptime, processes.
- **History** for live / 1 h / 6 h / 24 h / 7 d / 30 d / 90 d: CPU and I/O wait, memory and swap, network
  in/out, disk read/write, every temperature sensor, load 1/5/15.
- **CPU:** user, system, I/O wait, steal, idle, every core, frequency, context switches and interrupts.
- **Memory:** used by apps, buffers, cache, free, shared; swap with paging rates.
- **Network:** every interface with rates, totals, errors, link speed and addresses (bridges hidden by default).
- **Disks:** per-device throughput, IOPS and busy time; every file system with free space and inodes,
  NFS/SMB included (a hung mount can't stall a reading); Linux software RAID.
- **Sensors:** CPU package and cores, each NVMe drive by name, chipset, Wi-Fi card, fans.
- **Processes:** the busiest and the biggest, with user, threads, state, disk I/O and the container they run in.
- **Containers:** state and health, CPU, memory against the limit, network and block I/O, uptime, restarts,
  compose project and ports.
- **Container logs:** any container's log, or every running container merged by time; follow new lines
  live, filter, errors only, times, wrap, the last 200–5,000 lines, download. Logs are for the server's
  owner only (they tend to hold secrets); agents serve them too, Glances doesn't.
- **Drives:** the SMART health of every disk, a drop-in for Scrutiny: failing, worth watching or
  healthy in words (the drive's own verdict, attributes at the maker's failure threshold, reallocated,
  pending and uncorrectable sectors, NVMe media errors, spare space and wear, failed self-tests, running
  hot), temperature, power-on time, data written; hourly history of temperature, bad sectors, wear and
  every attribute; the self-test log. A drive that stops answering shows as *missing* — a dying disk
  often just disappears. One page lists every drive of every server, worst first, and an import brings
  Scrutiny's history over. Read with `smartctl` every 15 minutes, without waking sleeping disks.
- **Scheduled jobs:** every systemd timer (your own `--user` ones and the ones an admin put in `/etc`)
  with its schedule in words, last run, how long it took, the last line it wrote, the next run and the
  week's runs and failures, grouped (Music, Backups, System… guessed from the name, yours to change).
  Run one now, pause or resume its schedule, read each run's log. The *Activity* view is the feed of runs
  that did something or failed, across every job — what your watchdogs actually fixed. Failures and runs
  that wrote output are kept 30 days; quiet runs only count, so a job running every 10 s costs nothing.
- **Pocket apps' own jobs** on the same tab: the jobs Pocket apps run themselves (Pocket Money's day review,
  product check and reminders, Pocket Backups' backups, checks and prunes) with their runs, failures and
  missed runs, and Run now — read through a Pocket Core app link as the server's owner, nothing to paste.
  Apps join by implementing the small [jobs contract](docs/jobs.md); switching a job off stays in the app.
- **Internet:** speed tests of the connection the app sits on (Ookla's Speedtest CLI, which the image
  ships): on a schedule (every 15 minutes to once a day, off the hour) or by hand, with a live view of
  the test as it runs. Download, upload, ping, jitter, packet loss and **latency under load**
  (bufferbloat, graded A+ to F) against what your plan promises; speed and latency history with the plan
  and the slow line drawn in; typical / worst-10 % / worst per range and how often the minimums were met;
  a weekday × time-of-day map of when it's slowest; every public IP the line had and when it changed.
  A failed or slow scheduled test gets a second look 10 minutes later, a test can wait while the box is
  busy moving data (and every test records how busy it was), notes per test, CSV export, and an import
  of Speedtest Tracker's `database.sqlite` so the history comes along.
- **Uptime:** checks of websites (status code, a word that must or mustn't be on the page, the HTTPS
  certificate's expiry), TCP ports, DNS lookups at the resolver of your choice, and **push heartbeats**
  that scripts and cron jobs send to `/api/push/<token>` — no call within the window counts as a failure.
  Each check retries before it counts as down, keeps every result for a week and uptime per day for 13
  months, and shows a beat bar, response-time chart and every outage. Checks run from the machine the app
  runs on. A public **status page** (`/status/<slug>`) lists the checks you pick — names, up or down and
  uptime only. It is a drop-in for **Uptime Kuma**: Kuma's push URLs (`/api/push/<token>?status=up&msg=&ping=`),
  its status page JSON (`/api/status-page/<slug>`, `/api/status-page/heartbeat/<slug>` — Homepage's
  `uptimekuma` widget reads it) and its `monitor_status` / `monitor_response_time` lines on `/metrics`
  all work, and an import takes Kuma's JSON backup — or, with [`scripts/kuma-export.py`](scripts/kuma-export.py)
  run on a copy of `kuma.db`, its history too — keeping push tokens so scripts only change the host.

## Alerts

Each server comes with sensible rules: offline for 2 minutes, CPU over 90 % for 10 minutes, memory over
90 %, any disk over 90 %, any sensor over 90 °C, an unhealthy or crashed container, a degraded RAID
array. Change the limits, add rules for one mount, sensor or container, or switch them off. An alert
fires when its condition has held for the rule's duration, clears with a little hysteresis so it
doesn't flap, and both ends are sent through **Apprise**, **ntfy** or a **webhook** to the owner and to
everyone the server is shared with. A container that you stop on purpose (exit 0, 137, 143) is not a crash.
The *scheduled jobs* rule fires when a job fails, has been running for over 6 hours, missed its run, or
was left enabled without a running timer; mute one job from its menu.
Speed test rules count *tests in a row* instead of minutes: *speed test failed* (the connection is down),
*download* or *upload under* so many Mbps, *ping over* so many ms. Turning scheduled tests on adds them,
starting from the minimums you set.
Drives have four: *drive failing* (critical; also when a drive has been missing for an hour), *bad
sectors* over a count (0 by default — set it to today's count to hear only about new ones), *wear* over
80 % and *drive temperature* over the drive's own limit for 10 minutes.
Uptime checks have two rules: *uptime check down* (after the check's own retries; mute one check from its
menu) and *certificate expiring* within so many days (14 by default).

## More machines

Run the agent on any Linux machine and add it under *Settings → Servers*:

```sh
docker run -d --name pocket-monitoring-agent --restart unless-stopped \
  --user 0:0 --privileged --pid host --network host \
  -v /:/host/root:ro,rslave -v /var/run/docker.sock:/var/run/docker.sock:ro \
  -e AGENT_TOKEN=$(openssl rand -hex 24) -e AGENT_PORT=8193 \
  ghcr.io/abjelosevic88/pocket-homelab-monitoring:latest agent
```

(`--privileged` is for drive health: SMART needs root and the raw disks — leave it out and everything
but the Drives tab still works) or the binary itself, as root for drive health and `smartctl` on the
PATH: `AGENT_TOKEN=… pocket-monitoring agent`. It serves a few authenticated endpoints
and keeps nothing on disk but the list of jobs you paused. The binary agent also reports the machine's
systemd timers (the container can't see systemd).

**This box's scheduled jobs** when the app runs in a container: systemd isn't reachable from inside, so
run the small jobs helper on the host, as the user whose timers you want, and point the app at it:

```sh
AGENT_TOKEN=$(openssl rand -hex 24) HOST=127.0.0.1 AGENT_PORT=8205 pocket-monitoring jobs-agent
# in the app's environment (network_mode: host reaches 127.0.0.1):
JOBS_URL=http://127.0.0.1:8205  JOBS_TOKEN=<the same token>
```

Pausing a job stops its timer and remembers it (the helper stops it again after a reboot); it never
runs `systemctl disable`, which would delete a unit that is a symlink into the unit directory. A machine that already runs **Glances 4** (`glances -w`) can be added directly
by its address — no agent needed.

## Run it

```yaml
services:
  pocket-monitoring:
    image: ghcr.io/abjelosevic88/pocket-homelab-monitoring:latest
    container_name: pocket-monitoring
    restart: unless-stopped
    pid: host            # see every process on the box
    network_mode: host   # see the real network interfaces
    group_add: ["988"]   # the docker group's id on your host: getent group docker
    environment:
      PORT: "8080"
      TZ: Europe/Berlin
      BASE_URL: https://monitoring.example.com
    volumes:
      - ./data:/data
      - /:/host/root:ro,rslave                          # file systems and /etc/os-release
      - /var/run/docker.sock:/var/run/docker.sock:ro    # containers
    # drive health (SMART) of this box's disks: root and the raw disks
    user: "0:0"
    privileged: true
```

Open it, create the first account, and *This server* is already there. Everything else is in
[docs/configuration.md](docs/configuration.md); the HTTP API is in [docs/api.md](docs/api.md).

**Pocket Core.** With `CORE_URL` set it registers as `monitoring`, people sign in with Pocket Core,
paired phones' tokens work, alerts are published as `monitoring.alert` / `monitoring.resolved`, an
uptime check's TLS certificate end date as `monitoring.cert_changed` (when first seen or renewed), and
other Pocket apps can be linked to read your servers' status (`monitoring:read`). For admins only,
Pocket Insights can read the box's uptime per check and day and its outages (`homelab:admin-read`, no
personal data; [docs/api.md](docs/api.md#box-wide-uptime-for-admins-pocket-insights)).

Pocket Search, Pocket Day and Pocket Hub find Monitoring on their own, with nothing to set up in any
of them: your uptime checks and servers turn up in Search (`!monitoring jellyfin`, `!status`), Hub
shows a "Box status" widget with what is down now, then warnings such as a disk nearly full, and CPU,
memory and disk, and the day's outages and alerts are offered to the journal (a day when nothing went
wrong stays empty). These only read what the app has already measured; nothing in them runs a check.
The routes are in [docs/api.md](docs/api.md#pocket-search-pocket-day-and-pocket-hub).

## Build

```sh
make            # web UI + binary
make run        # no login, demo history
make test
make docker
```

## License

MIT
