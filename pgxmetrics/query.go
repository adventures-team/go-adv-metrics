package pgxmetrics

import (
	"context"
	"strings"
	"time"

	"github.com/VictoriaMetrics/metrics"
	"github.com/jackc/pgx/v5"
)

type queryInfoKey struct{}

type queryInfo struct {
	started  time.Time
	inflight *metrics.Gauge
}

// TraceQueryStart implements [pgx.QueryTracer] and collects the following metrics:
//   - pgx_queries_inflight - queries being processed right now (gauge)
func (t Tracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	cfg := conn.Config()
	host := cfg.Host
	database := cfg.Database
	inflight := t.ms.Name("pgx_queries_inflight").Str("host", host).Str("database", database).GetOrCreateGauge(nil)

	inflight.Inc()

	return context.WithValue(ctx, queryInfoKey{}, &queryInfo{
		started:  time.Now(),
		inflight: inflight,
	})
}

// TraceQueryEnd implements [pgx.QueryTracer] and collects the following metrics:
//   - pgx_queries_total - total queries (counter)
//   - pgx_queries_duration_seconds - average query duration (histogram)
//   - pgx_queries_error - queries that resulted in error (counter)
func (t Tracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	qiI := ctx.Value(queryInfoKey{})
	if qiI == nil {
		return
	}

	qi, ok := qiI.(*queryInfo)
	if !ok {
		return
	}

	cfg := conn.Config()
	host := cfg.Host
	database := cfg.Database

	tag := data.CommandTag.String()
	command, _, _ := strings.Cut(tag, " ")

	switch command {
	case "SELECT", "INSERT", "UPDATE", "DELETE":
	default: // avoid high-cardinality label values
		command = "other"
	}

	t.ms.Name("pgx_queries_total").Str("host", host).Str("database", database).Str("command", command).GetOrCreateCounter().Inc()
	t.ms.Name("pgx_queries_duration_seconds").Str("host", host).Str("database", database).Str("command", command).GetOrCreateHistogram().UpdateDuration(qi.started)

	qi.inflight.Dec()

	if data.Err != nil {
		level := "logic"
		if tag == "" {
			level = "fatal"
		}

		t.ms.Name("pgx_queries_error").Str("host", host).Str("database", database).Str("command", command).Str("level", level).GetOrCreateCounter().Inc()
	}
}
