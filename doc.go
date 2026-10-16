/*
Package advmetrics implements [github.com/VictoriaMetrics/metrics] library initialization using settings
provided in the [github.com/onlineconf/onlineconf].

To collect metrics, you can use:
  - [github.com/adventures-team/go-adv-metrics/set] - prefixed metric names with fast high-level labels API, or
  - use the VictoriaMetrics library directly: [metrics.Set], or
  - any other type that implements [PrometheusWriter] interface.

This library provides some high-level metrics collectors:
  - [net/http]-compatible middleware for collecting the http server metrics: [github.com/adventures-team/go-adv-metrics/httpmetrics]
  - pgx-compatible tracker for collecting the PostgreSQL database query and pool metrics: [github.com/adventures-team/go-adv-metrics/pgxmetrics]

# Settings and defaults

  - /mode - "pull", "push", or "hybrid". Default: "push"
  - /push_url - Metrics server URL in push or hybrid mode. Mandatory.
  - /push_interval - The interval between periodic pushes. 0 is used to turn off periodic pushes,
    only the final push when the [Metrics.Stop] method is called is performed. Use 0 for
    short-lived jobs or in hybrid mode.	Default: 30s in push mode and 0 in hybrid mode.
  - /push_timeout - Affects the final push only (performed on the app shutdown in push or hybrid modes). Default: 1m
  - /namespace_env - Push only: add the "namespace" label with the value of this env var. Set to "" to disable
    the "namespace" label. Default: "NAMESPACE"
  - /extra_labels - Push only: comma-separated list of extra labels added to each metric (e.g., the standard env label,
    which is redundant when dev and prod environments are fully separated, including the metrics receivers). Format: label=value.
  - /pull_endpoint - Metrics endpoint in pull or hybrid mode. Default: /metrics
  - /pull_bind_addr - Used in pull or hybrid mode. Default: localhost:6000
  - /pull_timeout - Maximum duration for reading the pull request ([http.Server.ReadTimeout]). Default: 30s
  - /write_system_metrics - Perform [metrics.WriteProcessMetrics] and [metrics.WriteFDMetrics]
    during each push or pull. Affects all modes. Default: false.

Currently, a restart is required to apply any setting except for /write_system_metrics.

# Example

	// on server startup
	ms := advmetricsset.New()
	m, err := advmetrics.New(conf.Subtree("/victoria"), "my_app", ms)
	if err != nil {
		log.Fatal(err)
	}

	err = m.Start()
	if err != nil {
		log.Fatal(err)
	}

	// on server shutdown
	err = m.Stop()
	if err != nil {
		log.Fatal(err)
	}
*/
package advmetrics
