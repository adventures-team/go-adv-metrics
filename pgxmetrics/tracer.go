// Package pgxmetrics provides [Tracer] type for collecting the database metrics.
//
// To collect query and pool metrics, assign the [Tracer] instance to [pgx.ConnConfig.Tracer].
// Busy connection metrics will be collected only if the [pgxpool] is used.
//
// If your application uses some other tracers (e.g. for implementing adjustable connection timeouts),
// you can use [github.com/jackc/pgx/v5/multitracer] package to combine multiple tracers into one.
//
// Example:
//
//	import (
//	    "github.com/jackc/pgx/v5/pgxpool"
//	    ams "github.com/adventures-team/go-adv-metrics/set"
//	    "github.com/adventures-team/go-adv-metrics/pgxmetrics"
//	)
//
//	// using pgxpool (web servers, queue/event bus consumers, etc):
//	cfg, err := pgxpool.ParseConfig(databaseDSN)
//	if err != nil { ... }
//	ms := ams.New()
//	cfg.ConnConfig.Tracer = pgxmetrics.New(ms)
//	pool, err := pgxpool.NewWithConfig(ctx, cfg)
//
//	// using a single connection (one-shot cron jobs, cli tools, etc):
//	cfg, err := pgx.ParseConfig(databaseDSN)
//	if err != nil { ... }
//	cfg.Tracer = pgxmetrics.New(ms)
//	conn, err := pgx.ConnectConfig(ctx, cfg)
package pgxmetrics

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	advmetricsset "github.com/adventures-team/go-adv-metrics/set"
)

// Tracer implements [pgx.QueryTracer] and also can track pgxpool stats. The following metrics are recorded:
//
// As [pgx.QueryTracer] (collected for pools and single connections):
//   - pgx_queries_total - total queries (counter)
//   - pgx_queries_duration_seconds - average query duration (histogram)
//   - pgx_queries_inflight - queries being processed right now (gauge)
//   - pgx_queries_error - queries that resulted in error (counter)
//
// As [pgx.ConnectTracer] (collected for pools and single collections):
//   - pgx_connections - connections to the database (kind="total") (gauge)
//   - pgx_connection_errors - errors during establishing new connections (counter)
//   - pgx_connection_duration_seconds - time spent while establishing new connections (histogram)
//
// As [pgxpool.AcquireTracer] and [pgxpool.ReleaseTracer] (collected for pools only):
//   - pgx_connections - active connections to the database (kind="active")
//
// Labels:
//   - host
//   - database
//   - command - "SELECT", "INSERT", "UPDATE", "DELETE", or "other"
//     (only "pgx_queries_total", "pgx_queries_duration_seconds", and "pgx_queries_error" metrics)
//   - level - only the "pgx_queries_error" metric: "logic" (errors having an SQL status) or "fatal" (errors without an SQL status, e.g., transport errors)
//   - kind - "total" and "active" (only the "pgx_connections" metric)
//   - table - only for "pgx_queries_total", "pgx_queries_duration_seconds", "pgx_queries_inflight",
//     and "pgx_queries_error" metrics, when the [QueryInfo] is passed using the context argument
//     of Query or Exec methods
//   - index - the same as the above
//
// Tracer can be assigned to [pgx.ConnConfig.Tracer] or [pgxpool.Config.Tracer] (which are the same since [pgx.ConnConfig] is embedded into [pgxpool.Config])
//
// Note that when using a single connection, it won't be counted as "active", which can be misleading.
// Use non-pooled connections only for short-lived jobs. A "daemon"-type workload, which runs for
// significant period of time and occasionally makes queries, must use a pool.
type Tracer struct {
	ms advmetricsset.Set
}

var (
	_ pgx.QueryTracer       = Tracer{}
	_ pgx.ConnectTracer     = Tracer{}
	_ pgxpool.AcquireTracer = Tracer{}
	_ pgxpool.ReleaseTracer = Tracer{}
)

// New returns the [Tracer] using the provided [advmetricsset.Set] for metrics tracking.
func New(ms advmetricsset.Set) Tracer {
	return Tracer{ms: ms}
}

// QueryInfo contains additional label values that can be passed using the context
// argument of Query or Exec methods (see [QueryInfo.WithContext]). This can be used
// to set the corresponding labels of "pgx_queries_total", "pgx_queries_duration_seconds",
// "pgx_queries_inflight", and "pgx_queries_error" metrics. These labels aren't set
// if there's no QueryInfo in the context.
type QueryInfo struct {
	Table string // table label
	Index string // index label
}

type ctxQueryInfo struct{}

// WithContext returns the derived context containing the [QueryInfo] value.
func (qi *QueryInfo) WithContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxQueryInfo{}, qi)
}

// QueryInfoFromContext extracts [QueryInfo] from the supplied context.
// If there's no QueryInfo value in the context, nil is returned.
func QueryInfoFromContext(ctx context.Context) *QueryInfo {
	if qi := ctx.Value(ctxQueryInfo{}); qi != nil {
		return qi.(*QueryInfo)
	}

	return nil
}
