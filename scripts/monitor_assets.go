package scripts

import _ "embed"

//go:embed monitor_fleet.py
var Monitor string

//go:embed rp-monitor.service
var MonitorService string

//go:embed rp-monitor.timer
var MonitorTimer string
