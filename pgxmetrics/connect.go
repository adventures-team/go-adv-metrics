package pgxmetrics

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type connectInfoKey struct{}

// TraceConnectStart implements [pgx.ConnectTracer] and traces a connection establishment time.
func (Tracer) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return context.WithValue(ctx, connectInfoKey{}, time.Now())
}

// TraceConnectEnd implements [pgx.ConnectTracer] and collects the following metrics:
//   - pgx_connections{kind="total"} - total connections (including pooled and single connections) (gauge)
//   - pgx_connection_errors - errors during establishing new connections (counter)
//   - pgx_connection_duration_seconds - time spent while establishing new connections (histogram)
func (t Tracer) TraceConnectEnd(ctx context.Context, data pgx.TraceConnectEndData) {
	cfg := data.Conn.Config()

	if data.Err != nil {
		t.ms.Name("pgx_connection_errors").Str("host", cfg.Host).Str("database", cfg.Database).GetOrCreateCounter().Inc()
		return
	}

	startedI := ctx.Value(connectInfoKey{})
	if startedI == nil {
		return
	}

	started, ok := startedI.(time.Time)
	if !ok {
		return
	}

	t.ms.Name("pgx_connection_duration_seconds").Str("host", cfg.Host).Str("database", cfg.Database).GetOrCreateHistogram().UpdateDuration(started)

	total := t.ms.Name("pgx_connections").Str("host", cfg.Host).Str("database", cfg.Database).Str("kind", "total").GetOrCreateGauge(nil)
	disconnectChan := data.Conn.PgConn().CleanupDone()

	total.Inc()

	go func() {
		<-disconnectChan
		total.Dec()
	}()
}
