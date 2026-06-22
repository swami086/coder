package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
)

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Forge Mission Control</title>
  <style>
    body { font-family: system-ui, sans-serif; background: #0f0f0f; color: #e5e7eb; margin: 0; padding: 20px; }
    h1 { color: #f9fafb; font-size: 1.5rem; margin-bottom: 4px; }
    .subtitle { color: #9ca3af; font-size: 0.875rem; margin-bottom: 24px; }
    .badge { display: inline-block; padding: 2px 10px; border-radius: 9999px; font-size: 0.75rem; font-weight: 600; text-transform: uppercase; }
    .badge-healthy { background: #065f46; color: #6ee7b7; }
    .badge-degraded { background: #78350f; color: #fcd34d; }
    .badge-critical { background: #7f1d1d; color: #fca5a5; }
    .badge-ok { background: #064e3b; color: #34d399; }
    .badge-unreachable { background: #450a0a; color: #f87171; }
    .badge-unconfigured { background: #1f2937; color: #9ca3af; }
    table { width: 100%; border-collapse: collapse; background: #1f2937; border-radius: 8px; overflow: hidden; }
    th { background: #374151; color: #9ca3af; font-size: 0.75rem; text-transform: uppercase; padding: 10px 16px; text-align: left; }
    td { padding: 12px 16px; border-bottom: 1px solid #374151; font-size: 0.875rem; }
    tr:last-child td { border-bottom: none; }
    .ts { color: #6b7280; font-size: 0.75rem; }
    .overall { font-size: 1.25rem; font-weight: 700; margin: 12px 0 24px; }
  </style>
  <meta http-equiv="refresh" content="30">
</head>
<body>
  <h1>Forge Mission Control</h1>
  <p class="subtitle">Enterprise AI Development Infrastructure Status</p>
  {{if .Status}}
  <div class="overall">
    Overall: <span class="badge badge-{{.Status.Overall}}">{{.Status.Overall}}</span>
    <span class="ts">Last checked: {{.Status.CheckedAt.Format "2006-01-02 15:04:05 UTC"}}</span>
  </div>
  <table>
    <thead>
      <tr><th>Subsystem</th><th>Status</th><th>Details</th><th>Checked</th></tr>
    </thead>
    <tbody>
    {{range .Status.Subsystems}}
    <tr>
      <td><strong>{{.Name}}</strong></td>
      <td><span class="badge badge-{{.Status}}">{{.Status}}</span></td>
      <td>{{if .Details}}{{.Details}}{{else}}&mdash;{{end}}</td>
      <td class="ts">{{.CheckedAt.Format "15:04:05"}}</td>
    </tr>
    {{end}}
    </tbody>
  </table>
  {{else}}
  <p>Polling subsystems&#8230;</p>
  {{end}}
  <p class="ts" style="margin-top:16px">Auto-refreshes every 30s. JSON: <a href="/status" style="color:#60a5fa">/status</a> | Metrics: <a href="/metrics" style="color:#60a5fa">/metrics</a></p>
</body>
</html>`

var dashTmpl = template.Must(template.New("dashboard").Parse(dashboardHTML))

func serveDashboard(a *Aggregator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		status := a.Cached()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = dashTmpl.Execute(w, map[string]any{"Status": status})
	}
}

func serveStatus(a *Aggregator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := a.Poll(r.Context())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	}
}

func serveMetrics(a *Aggregator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := a.Cached()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if status == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, "# HELP forge_subsystem_healthy Whether a forge subsystem is healthy (1=ok, 0=degraded/unreachable)\n")
		fmt.Fprintf(w, "# TYPE forge_subsystem_healthy gauge\n")
		for _, s := range status.Subsystems {
			val := 0
			if s.Status == "ok" {
				val = 1
			}
			fmt.Fprintf(w, "forge_subsystem_healthy{name=%q} %d\n", s.Name, val)
		}
		fmt.Fprintf(w, "# HELP forge_mission_control_overall_healthy 1 if all subsystems healthy\n")
		fmt.Fprintf(w, "# TYPE forge_mission_control_overall_healthy gauge\n")
		overall := 0
		if status.Overall == "healthy" {
			overall = 1
		}
		fmt.Fprintf(w, "forge_mission_control_overall_healthy %d\n", overall)
	}
}
