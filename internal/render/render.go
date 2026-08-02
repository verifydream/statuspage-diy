package render

import (
	"fmt"
	"html/template"
	"strings"
	"time"

	"statuspagediy/internal/store"
)

type EndpointView struct {
	Name      string
	Type      string
	Target    string
	Status    string // up | down | degraded | unknown
	Uptime24h string
	Uptime7d  string
	Uptime30d string
	AvgLat    string
	Incidents []IncidentView
}

type IncidentView struct {
	Opened   string
	Closed   string
	Status   string
	Failures int
}

type PageData struct {
	Title     string
	Generated string
	Endpoints []EndpointView
}

func Render(title string, endpoints []store.Endpoint, db *store.DB) (string, error) {
	now := time.Now()
	data := PageData{Title: title, Generated: now.Format("2006-01-02 15:04:05 MST")}

	for _, e := range endpoints {
		ev := EndpointView{
			Name:   e.Name,
			Type:   e.Type,
			Target: e.Target,
			Status: "unknown",
		}
		if uptime, _, _, err := db.Aggregate(e.ID, now.Add(-24*time.Hour)); err == nil {
			ev.Uptime24h = fmt.Sprintf("%.2f%%", uptime)
		}
		if uptime, _, _, err := db.Aggregate(e.ID, now.Add(-7*24*time.Hour)); err == nil {
			ev.Uptime7d = fmt.Sprintf("%.2f%%", uptime)
		}
		if uptime, avgLat, total, err := db.Aggregate(e.ID, now.Add(-30*24*time.Hour)); err == nil {
			ev.Uptime30d = fmt.Sprintf("%.2f%%", uptime)
			ev.AvgLat = fmt.Sprintf("%d ms", int(avgLat))
			if total > 0 {
				switch {
				case uptime >= 99.9:
					ev.Status = "up"
				case uptime < 90:
					ev.Status = "down"
				default:
					ev.Status = "degraded"
				}
			}
		}
		if incs, err := db.IncidentHistory(e.ID, 10); err == nil {
			for _, inc := range incs {
				iv := IncidentView{
					Opened:   inc.OpenedAt.Format("2006-01-02 15:04"),
					Status:   inc.Status,
					Failures: inc.Failures,
				}
				if inc.ClosedAt.Valid {
					iv.Closed = inc.ClosedAt.Time.Format("2006-01-02 15:04")
				} else {
					iv.Closed = "—"
				}
				ev.Incidents = append(ev.Incidents, iv)
			}
		}
		data.Endpoints = append(data.Endpoints, ev)
	}

	t := template.Must(template.New("page").Parse(tmpl))
	var sb strings.Builder
	if err := t.Execute(&sb, data); err != nil {
		return "", err
	}
	return sb.String(), nil
}

const tmpl = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} — Status</title>
<style>
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;max-width:860px;margin:2rem auto;padding:0 1rem;color:#1a202c;background:#f7fafc}
h1{font-size:1.6rem;margin-bottom:.2rem}
.sub{color:#718096;font-size:.9rem;margin-bottom:1.5rem}
.card{background:#fff;border:1px solid #e2e8f0;border-radius:8px;padding:1rem 1.25rem;margin-bottom:1rem}
.badge{display:inline-block;padding:.2rem .6rem;border-radius:999px;font-size:.75rem;font-weight:600;color:#fff}
.badge.up{background:#38a169}.badge.down{background:#e53e3e}.badge.degraded{background:#dd6b20}.badge.unknown{background:#a0aec0}
.metrics{display:flex;gap:2rem;margin:.75rem 0;flex-wrap:wrap}
.metric .label{font-size:.75rem;color:#718096;text-transform:uppercase}
.metric .value{font-size:1.25rem;font-weight:600}
table{width:100%;border-collapse:collapse;font-size:.85rem}
th,td{text-align:left;padding:.4rem .5rem;border-bottom:1px solid #e2e8f0}
.footer{margin-top:2rem;color:#a0aec0;font-size:.8rem;text-align:center}
</style>
</head>
<body>
<h1>{{.Title}}</h1>
<div class="sub">Generated {{.Generated}} · Self-hosted status page</div>
{{range .Endpoints}}
<div class="card">
  <div><strong>{{.Name}}</strong> <span class="badge {{.Status}}">{{.Status}}</span> <span style="color:#718096;font-size:.85rem">{{.Type}} · {{.Target}}</span></div>
  <div class="metrics">
    <div class="metric"><div class="label">24h</div><div class="value">{{.Uptime24h}}</div></div>
    <div class="metric"><div class="label">7d</div><div class="value">{{.Uptime7d}}</div></div>
    <div class="metric"><div class="label">30d</div><div class="value">{{.Uptime30d}}</div></div>
    <div class="metric"><div class="label">Avg latency</div><div class="value">{{.AvgLat}}</div></div>
  </div>
  {{if .Incidents}}
  <table>
    <tr><th>Opened</th><th>Closed</th><th>Status</th><th>Failures</th></tr>
    {{range .Incidents}}<tr><td>{{.Opened}}</td><td>{{.Closed}}</td><td>{{.Status}}</td><td>{{.Failures}}</td></tr>{{end}}
  </table>
  {{else}}
  <div style="color:#718096;font-size:.85rem">No incidents recorded</div>
  {{end}}
</div>
{{end}}
<div class="footer">Powered by StatusPage DIY</div>
</body>
</html>`
