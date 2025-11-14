package advmetricsset

import (
	"time"

	"github.com/VictoriaMetrics/metrics"
)

func (n Name) GetOrCreateCounter() *metrics.Counter {
	return n.ms.GetOrCreateCounter(n.name())
}

func (n Name) GetOrCreateFloatCounter() *metrics.FloatCounter {
	return n.ms.GetOrCreateFloatCounter(n.name())
}

func (n Name) GetOrCreateGauge(f func() float64) *metrics.Gauge {
	return n.ms.GetOrCreateGauge(n.name(), f)
}

func (n Name) GetOrCreateHistogram() *metrics.Histogram {
	return n.ms.GetOrCreateHistogram(n.name())
}

func (n Name) GetOrCreatePrometheusHistogram() *metrics.PrometheusHistogram {
	return n.ms.GetOrCreatePrometheusHistogram(n.name())
}

func (n Name) GetOrCreatePrometheusHistogramExt(upperBounds []float64) *metrics.PrometheusHistogram {
	return n.ms.GetOrCreatePrometheusHistogramExt(n.name(), upperBounds)
}

func (n Name) GetOrCreateSummary() *metrics.Summary {
	return n.ms.GetOrCreateSummary(n.name())
}

func (n Name) GetOrCreateSummaryExt(window time.Duration, quantiles []float64) *metrics.Summary {
	return n.ms.GetOrCreateSummaryExt(n.name(), window, quantiles)
}

func (n Name) NewCounter() *metrics.Counter {
	return n.ms.NewCounter(n.name())
}

func (n Name) NewFloatCounter() *metrics.FloatCounter {
	return n.ms.NewFloatCounter(n.name())
}

func (n Name) NewGauge(f func() float64) *metrics.Gauge {
	return n.ms.NewGauge(n.name(), f)
}

func (n Name) NewHistogram() *metrics.Histogram {
	return n.ms.NewHistogram(n.name())
}

func (n Name) NewPrometheusHistogram() *metrics.PrometheusHistogram {
	return n.ms.NewPrometheusHistogram(n.name())
}

func (n Name) NewPrometheusHistogramExt(upperBounds []float64) *metrics.PrometheusHistogram {
	return n.ms.NewPrometheusHistogramExt(n.name(), upperBounds)
}

func (n Name) NewSummary() *metrics.Summary {
	return n.ms.NewSummary(n.name())
}

func (n Name) NewSummaryExt(window time.Duration, quantiles []float64) *metrics.Summary {
	return n.ms.NewSummaryExt(n.name(), window, quantiles)
}

func (n Name) UnregisterMetric() bool {
	return n.ms.UnregisterMetric(n.name())
}
