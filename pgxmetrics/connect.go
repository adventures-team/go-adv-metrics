package pgxmetrics

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type connectInfoKey struct{}

// connectInfo is what [Tracer.TraceConnectStart] leaves in the context for
// [Tracer.TraceConnectEnd]: the start time and the labels. The labels come
// from the configuration the connect starts with, since pgx gives
// TraceConnectEnd no connection when the connect fails.
type connectInfo struct {
	started  time.Time
	host     string
	database string
}

// TraceConnectStart implements [pgx.ConnectTracer] and traces a connection establishment time.
func (Tracer) TraceConnectStart(ctx context.Context, data pgx.TraceConnectStartData) context.Context {
	info := connectInfo{started: time.Now()}

	if data.ConnConfig != nil {
		info.host, info.database = data.ConnConfig.Host, data.ConnConfig.Database
	}

	return context.WithValue(ctx, connectInfoKey{}, info)
}

// TraceConnectEnd implements [pgx.ConnectTracer] and collects the following metrics:
//   - pgx_connections{kind="total"} - total connections (including pooled and single connections) (gauge)
//   - pgx_connection_errors - errors during establishing new connections (counter)
//   - pgx_connection_duration_seconds - time spent while establishing new connections (histogram)
//
// A failed connect has no connection, so its labels come from [Tracer.TraceConnectStart].
func (t Tracer) TraceConnectEnd(ctx context.Context, data pgx.TraceConnectEndData) {
	info, traced := ctx.Value(connectInfoKey{}).(connectInfo)
	if !traced && data.Conn != nil {
		cfg := data.Conn.Config()
		info.host, info.database = cfg.Host, cfg.Database
	}

	if data.Err != nil {
		t.ms.Name("pgx_connection_errors").Str("host", info.host).Str("database", info.database).GetOrCreateCounter().Inc()
		return
	}

	if !traced || data.Conn == nil {
		return
	}

	t.ms.Name("pgx_connection_duration_seconds").Str("host", info.host).Str("database", info.database).GetOrCreateHistogram().UpdateDuration(info.started)

	total := t.ms.Name("pgx_connections").Str("host", info.host).Str("database", info.database).Str("kind", "total").GetOrCreateGauge(nil)
	disconnectChan := data.Conn.PgConn().CleanupDone()

	total.Inc()

	go func() {
		<-disconnectChan
		total.Dec()
	}()
}
