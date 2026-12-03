// Package metrics, Prometheus registry'sini kurar. Global registry yerine
// acik bir registry kullanilir; testler birbirinin metrigini gormez.
// Etiketler yalnizca sinirli kumelerden olur: channel, status, kind, outcome (D28).
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// NewRegistry, Go calisma zamani ve surec metriklerini iceren bir registry doner.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return reg
}
