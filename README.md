# StatusPage DIY

Self-hosted uptime/status page generator. Monitors HTTP/TCP/DNS endpoints, stores history in SQLite, renders a public status page, alerts via Telegram/webhook.

Zero recurring cost vs Instatus/Betterstack ($20+/mo). YAML-first config — version-control your monitors with your infra.

## Features

- HTTP/TCP/DNS endpoint monitors with configurable intervals
- Consecutive-failure threshold → incident open; auto-close on recovery
- Response time + uptime aggregation (24h / 7d / 30d)
- Public status page (static HTML, no JS)
- Incident timeline per endpoint
- Telegram + webhook alerts on status change (with 5-min cooldown)

## Quick Start

```bash
cp config.example.yaml config.yaml   # edit monitors
go build -o statuspage-diy ./cmd/statuspagediy
./statuspage-diy -config config.yaml -addr :8080
# open http://localhost:8080
```

## Config

```yaml
title: "StatusPage DIY"
refresh_sec: 30   # status page re-render interval (seconds)

monitors:
  - name: "My API"
    type: http            # http | tcp | dns
    url: "https://api.example.com"   # http only
    target: "api.example.com:443"    # tcp/dns only
    interval: 60          # check interval (seconds)
    threshold: 3          # consecutive failures to open incident
    timeout: 10           # seconds

telegram:
  token: ""              # bot token (optional)
  chat_id: ""            # chat id (optional)

webhooks: []             # list of webhook URLs (optional)
```

## systemd

```bash
sudo cp deploy/statuspage-diy.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now statuspage-diy
```

## Layout

```
cmd/statuspagediy/   main: flags, HTTP server, signal handling
internal/config/     YAML config loader + validation + defaults
internal/store/      SQLite (WAL): endpoints, checks, incidents
internal/monitor/    per-endpoint ticker goroutines, failure state machine
internal/alert/      Telegram/webhook sender + HTTP/TCP/DNS probes
internal/render/     static HTML status page
```

## Tests

```bash
go test ./...
```
