package pgxmetrics

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TraceAcquireStart implements [pgxpool.AcquireTracer].
func (Tracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	return ctx
}

// TraceAcquireEnd implements [pgxpool.AcquireTracer] and collects the following metrics:
//   - pgx_connections{kind="active"} - connections being used (gauge)
func (t Tracer) TraceAcquireEnd(_ context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	if data.Err != nil {
		return
	}

	cfg := data.Conn.Config()
	t.ms.Name("pgx_connections").Str("host", cfg.Host).Str("database", cfg.Database).Str("kind", "active").GetOrCreateGauge(nil).Inc()
}

// TraceRelease implements [pgxpool.ReleaseTracer] and collects the following metrics:
//   - pgx_connections{kind="active"} - connections being used (gauge)
func (t Tracer) TraceRelease(_ *pgxpool.Pool, data pgxpool.TraceReleaseData) {
	cfg := data.Conn.Config()
	t.ms.Name("pgx_connections").Str("host", cfg.Host).Str("database", cfg.Database).Str("kind", "active").GetOrCreateGauge(nil).Dec()
}
