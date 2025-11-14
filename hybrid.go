package advmetrics

import "context"

// Hybrid mode combines both [Pull] and [Push] modes.
// It acts in [Pull] mode, and provides the final Push to prevent metric
// losses during the service shutdown.
// Implements [Metrics].
type Hybrid struct {
	pull Pull
	push Push
}

// NewHybrid creates a [Hybrid] instance.
func NewHybrid(conf OnlineConf, job string, writer PrometheusWriter) *Hybrid {
	return &Hybrid{
		pull: Pull{
			baseMetrics: baseMetrics{
				conf:   config{conf},
				writer: writer,
			},
		},
		push: Push{
			baseMetrics: baseMetrics{
				conf:   config{conf},
				writer: writer,
			},
			job:      job,
			isHybrid: true,
		},
	}
}

// Start starts both [Pull] and [Push]. The difference with plain [Push] mode is that
// the periodic push is disabled by default (if the /push_interval setting is omitted),
// and only the final push is performed when the application is shut down.
func (h *Hybrid) Start() error {
	if err := h.pull.Start(); err != nil {
		return err
	}

	return h.push.Start()
}

// StartCtx starts both [Pull] and [Push]. The difference with plain [Push] mode is that
// the periodic push is disabled by default (if the /push_interval setting is omitted),
// and only the final push is performed when the application is shut down.
//
// When ctx is cancelled, the metrics service is stopped.
func (h *Hybrid) StartCtx(ctx context.Context) error {
	if err := h.pull.StartCtx(ctx); err != nil {
		return err
	}

	return h.push.StartCtx(ctx)
}

// Stop stops both [Pull] and [Push]. The final push is performed.
func (h *Hybrid) Stop() error {
	if err := h.pull.Stop(); err != nil {
		return err
	}

	return h.push.Stop()
}
