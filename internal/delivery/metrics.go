package delivery

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// Metrics gonderim metrikleridir (D28). Etiketler yalnizca channel ve status;
// kampanya id'si etiket olmaz.
type Metrics struct {
	deliveries   *prometheus.CounterVec
	latency      *prometheus.HistogramVec
	rateLimitedC *prometheus.CounterVec
}

// NewMetrics metrikleri reg'e kaydeder. Kuyruk derinligi ve en eski bekleyen
// satirin yasi scrape aninda store'dan okunur.
func NewMetrics(reg prometheus.Registerer, store repository.DeliveryStore, clk clock.Clock) *Metrics {
	m := &Metrics{
		deliveries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "scc_deliveries_total", Help: "Gonderim denemelerinin sonuclari.",
		}, []string{"channel", "status"}),
		latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "scc_provider_latency_seconds", Help: "Provider cagrisinin suresi.",
			Buckets: prometheus.DefBuckets,
		}, []string{"channel"}),
		rateLimitedC: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "scc_provider_rate_limited_total", Help: "Provider'dan gelen 429 sayisi.",
		}, []string{"channel"}),
	}
	reg.MustRegister(m.deliveries, m.latency, m.rateLimitedC, &queueCollector{store: store, clk: clk})
	return m
}

func (m *Metrics) count(channel, status string, n int) {
	if m != nil && n > 0 {
		m.deliveries.WithLabelValues(channel, status).Add(float64(n))
	}
}

func (m *Metrics) observe(channel string, d time.Duration) {
	if m != nil {
		m.latency.WithLabelValues(channel).Observe(d.Seconds())
	}
}

func (m *Metrics) markRateLimited(channel string) {
	if m != nil {
		m.rateLimitedC.WithLabelValues(channel).Inc()
	}
}

var (
	queueDepthDesc = prometheus.NewDesc("scc_queue_depth", "Zamani gelmis bekleyen satir sayisi.", []string{"channel"}, nil)
	oldestAgeDesc  = prometheus.NewDesc("scc_oldest_pending_age_seconds", "Zamani gelmis en eski satirin bekleme suresi.", []string{"channel"}, nil)
)

type queueCollector struct {
	store repository.DeliveryStore
	clk   clock.Clock
}

func (c *queueCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- queueDepthDesc
	ch <- oldestAgeDesc
}

func (c *queueCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stats, err := c.store.QueueStats(ctx, c.clk.Now())
	if err != nil {
		return
	}
	for channel, s := range stats {
		ch <- prometheus.MustNewConstMetric(queueDepthDesc, prometheus.GaugeValue, float64(s.Depth), channel)
		ch <- prometheus.MustNewConstMetric(oldestAgeDesc, prometheus.GaugeValue, s.OldestAge.Seconds(), channel)
	}
}
