# go-adv-metrics

[![Go Reference](https://pkg.go.dev/badge/github.com/adventures-team/go-adv-metrics.svg)](https://pkg.go.dev/github.com/adventures-team/go-adv-metrics)

Metrics delivery and collection for Go services, built on top of
[VictoriaMetrics/metrics](https://github.com/VictoriaMetrics/metrics).

The library takes care of the plumbing that every service otherwise repeats: it reads
the metrics settings from [OnlineConf](https://github.com/onlineconf/onlineconf), starts
the periodic push or the scrape endpoint, performs the final push on shutdown, and ships
ready-made collectors for HTTP servers and PostgreSQL clients. The metrics themselves are
regular VictoriaMetrics counters, gauges, histograms and summaries in the Prometheus
text format.

## Features

- **Three delivery modes**, selected by configuration rather than code:
  - `push` — periodic push to the metrics server with the `job`, `instance` and
    `namespace` labels added automatically;
  - `pull` — a built-in HTTP endpoint for scraping (labels are left to the scraper);
  - `hybrid` — the scrape endpoint plus a final push on shutdown, so the last metrics
    of a terminating pod or a short-lived job are not lost.
- **Configuration through OnlineConf.** Settings are read via the small
  `advmetrics.OnlineConf` interface, so any other configuration source can be adapted.
- **`set` package** — a `metrics.Set` wrapper with metric name prefixes and a chained
  labels API (`Name("x").Str("a", "b").Int("n", 1)`), which is less error-prone and
  2–3x faster than building metric names with `fmt.Sprintf`.
- **`httpmetrics` package** — `net/http`-compatible middleware for request metrics.
- **`pgxmetrics` package** — a [pgx](https://github.com/jackc/pgx) tracer for query and
  connection pool metrics.
- **Bring your own set.** The `set` package is optional: the delivery and configuration
  layer depends only on the `PrometheusWriter` interface, i.e. a `WritePrometheus(io.Writer)`
  method, so a plain VictoriaMetrics `*metrics.Set` can be used instead
  (`advmetrics.New(conf, job, metrics.NewSet())`). The `set` package likewise works without
  the delivery layer. Only the collectors take a `Set`, and `FromVictoriaSet` wraps an
  existing `*metrics.Set` for them.
- Optional process and file descriptor metrics.

## Installation

```sh
go get github.com/adventures-team/go-adv-metrics
```

Go 1.25 or newer is required.

## Quick start

```go
import (
	"log"

	advmetrics "github.com/adventures-team/go-adv-metrics"
	ams "github.com/adventures-team/go-adv-metrics/set"
)

func main() {
	ms := ams.New()                 // non-prefixed set for httpmetrics, pgxmetrics and other libraries
	app := ms.WithPrefix("my_app_") // the same storage, prefixed names for the application metrics

	// conf implements advmetrics.OnlineConf, e.g. the /my_app/victoria subtree.
	// "my_app" becomes the job label in push and hybrid modes.
	m, err := advmetrics.New(conf, "my_app", ms)
	if err != nil {
		log.Fatal(err)
	}

	if err := m.Start(); err != nil {
		log.Fatal(err)
	}

	// my_app_jobs_processed_total{queue="email",priority="1"}
	app.Name("jobs_processed_total").Str("queue", "email").Int("priority", 1).GetOrCreateCounter().Inc()

	// On shutdown: stops the service and, in push and hybrid modes, performs the final push.
	// Do not exit before Stop returns, otherwise the last metrics may be lost.
	if err := m.Stop(); err != nil {
		log.Print(err)
	}
}
```

Use `StartCtx` instead of `Start` to stop the service when a context is cancelled;
the final push is still performed by `Stop` only.

## Configuration

The most important settings (paths are relative to the OnlineConf subtree passed to
`advmetrics.New`):

| Setting                 | Default                             | Description                                                                                        |
|-------------------------|-------------------------------------|----------------------------------------------------------------------------------------------------|
| `/mode`                 | `push`                              | `push`, `pull` or `hybrid`                                                                         |
| `/push_url`             | —                                   | Metrics server URL (e.g. the `/api/v1/import/prometheus` endpoint of vmagent or VictoriaMetrics). Mandatory in push and hybrid modes |
| `/push_interval`        | `30s` in push mode, `0` in hybrid   | Period of pushes. `0` disables periodic pushes, only the final push on `Stop` is performed         |
| `/pull_bind_addr`       | `localhost:6000`                    | Address of the scrape endpoint in pull and hybrid modes                                           |
| `/pull_endpoint`        | `/metrics`                          | Path of the scrape endpoint                                                                        |
| `/write_system_metrics` | `false`                             | Add process and file descriptor metrics to each push or pull                                       |

Push timeouts, extra labels and the remaining settings are described in the
[package documentation](https://pkg.go.dev/github.com/adventures-team/go-adv-metrics).
Except for `/write_system_metrics`, changes require an application restart.

## Collectors

Both collectors take the non-prefixed `Set`, so infrastructure metrics keep their standard
names regardless of the application prefix.

### HTTP server

```go
mw := httpmetrics.New(ms, httpmetrics.WithPathCleaner(stripIDs)) // the path cleaner is optional

mux := http.NewServeMux()
mux.Handle("GET /users/{id}", mw(http.HandlerFunc(getUser)))
// with chi: r.Use(httpmetrics.New(ms))
```

Records `http_requests_total`, `http_request_duration_seconds` and `http_requests_inflight`
with the `method`, `path` and `status` labels. Use `WithPathCleaner` to strip IDs from
paths and keep the label cardinality low.

### PostgreSQL (pgx)

```go
cfg, err := pgxpool.ParseConfig(dsn)
// ...
cfg.ConnConfig.Tracer = pgxmetrics.New(ms) // for a single connection: pgx.ConnConfig.Tracer
pool, err := pgxpool.NewWithConfig(ctx, cfg)
```

Records query metrics (`pgx_queries_total`, `pgx_queries_duration_seconds`,
`pgx_queries_inflight`, `pgx_queries_error`) and connection metrics
(`pgx_connections{kind="total"|"active"}`, connection errors and durations).
All of them carry the `host` and `database` labels; query totals, durations and errors
also carry `command`. Pass a `pgxmetrics.QueryInfo` through the query context to add
the `table` and `index` labels. The active connections gauge requires `pgxpool`.

## Documentation

- [API reference on pkg.go.dev](https://pkg.go.dev/github.com/adventures-team/go-adv-metrics)
- [DOCUMENTATION.md](DOCUMENTATION.md) — the same reference as Markdown, generated from
  the doc comments by `make doc`

## Development

`make all` formats the code, tidies the dependencies, runs the tests with the race detector
and coverage, lints with golangci-lint and regenerates the Markdown documentation.

## License

[MIT](../LICENSE)
