package advmetrics

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/VictoriaMetrics/metrics"
)

// PrometheusWriter is any [metrics.Set]-like type.
type PrometheusWriter interface {
	WritePrometheus(w io.Writer)
}

// Metrics is implemented by [Push], [Pull] and [Hybrid] types.
type Metrics interface {
	// Start starts the metrics service.
	Start() error

	// StartCtx starts the metrics service. When ctx is cancelled, the metrics
	// service is stopped.
	StartCtx(context.Context) error

	// Stop stops the metrics service. In push or hybrid mode, the final push
	// is performed.
	//
	// Application should not exit before the Stop method returns
	// to prevent metric data losses.
	Stop() error
}

// New returns [Push], [Pull] or [Hybrid] instance depending on the /mode setting.
// By default, [Push] is returned.
//
// The job parameter is used in push and hybrid modes only to specify the `job`
// label (an application name).
func New(conf OnlineConf, job string, writer PrometheusWriter) (Metrics, error) {
	switch mode := (config{conf}).getMode(); mode {
	case ModePull:
		return NewPull(conf, writer), nil
	case ModePush:
		return NewPush(conf, job, writer), nil
	case ModeHybrid:
		return NewHybrid(conf, job, writer), nil
	default:
		return nil, errors.New("advmetrics.New: unknown mode " + mode)
	}
}

type baseMetrics struct {
	mu     sync.Mutex
	conf   config
	writer PrometheusWriter
}

func (bm *baseMetrics) writeMetrics(w io.Writer) {
	if bm.conf.getWriteSystemMetrics() {
		metrics.WriteProcessMetrics(w)
		metrics.WriteFDMetrics(w)
	}

	bm.writer.WritePrometheus(w)
}
