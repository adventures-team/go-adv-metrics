package pgxmetrics

import (
	"context"
	"strings"
	"time"

	"github.com/VictoriaMetrics/metrics"
	"github.com/jackc/pgx/v5"

	advmetricsset "github.com/adventures-team/go-adv-metrics/set"
)

type queryStartKey struct{}

type queryStart struct {
	started  time.Time
	inflight *metrics.Gauge
}

func (t Tracer) queryMetric(ctx context.Context, cfg *pgx.ConnConfig, name string) advmetricsset.Name {
	m := t.ms.Name(name).Str("host", cfg.Host).Str("database", cfg.Database)

	if qi := QueryInfoFromContext(ctx); qi != nil {
		m = m.Str("table", qi.Table)
		if qi.Index == "" {
			return m
		}

		return m.Str("index", qi.Index)
	}

	return m
}

// TraceQueryStart implements [pgx.QueryTracer] and collects the following metrics:
//   - pgx_queries_inflight - queries being processed right now (gauge)
func (t Tracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	cfg := conn.Config()
	inflight := t.queryMetric(ctx, cfg, "pgx_queries_inflight").GetOrCreateGauge(nil)

	inflight.Inc()

	return context.WithValue(ctx, queryStartKey{}, &queryStart{
		started:  time.Now(),
		inflight: inflight,
	})
}

// TraceQueryEnd implements [pgx.QueryTracer] and collects the following metrics:
//   - pgx_queries_total - total queries (counter)
//   - pgx_queries_duration_seconds - average query duration (histogram)
//   - pgx_queries_error - queries that resulted in error (counter)
func (t Tracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	qsI := ctx.Value(queryStartKey{})
	if qsI == nil {
		return
	}

	qs, ok := qsI.(*queryStart)
	if !ok {
		return
	}

	cfg := conn.Config()

	tag := data.CommandTag.String()
	command, _, _ := strings.Cut(tag, " ")

	switch command {
	case "SELECT", "INSERT", "UPDATE", "DELETE":
	default: // avoid high-cardinality label values
		command = "other"
	}

	t.queryMetric(ctx, cfg, "pgx_queries_total").Str("command", command).GetOrCreateCounter().Inc()
	t.queryMetric(ctx, cfg, "pgx_queries_duration_seconds").Str("command", command).GetOrCreateHistogram().UpdateDuration(qs.started)

	qs.inflight.Dec()

	if data.Err != nil {
		level := "logic"
		if tag == "" {
			level = "fatal"
		}

		t.queryMetric(ctx, cfg, "pgx_queries_error").Str("command", command).Str("level", level).GetOrCreateCounter().Inc()
	}
}
