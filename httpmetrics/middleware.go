// Package httpmetrics provides [net/http]-compatible [Middleware] for collecting
// the http server request metrics.
//
// Example (with standard library's [http.ServeMux]):
//
//	import (
//	    "net/http"
//	    ams "github.com/adventures-team/go-adv-metrics/set"
//	    "github.com/adventures-team/go-adv-metrics/httpmetrics"
//	)
//
//	m := http.NewServeMux()
//	ms := ams.New()
//	middleware := httpmetrics.New(ms, httpmetrics.WithPathCleaner(removeUserIDFunc))
//
//	m.Handle("GET /path/to/{user}", middleware(handler))
//
// Example (with chi):
//
//	r := chi.NewRouter()
//	ms := ams.New()
//
//	r.Use(httpmetrics.New(ms, httpmetrics.WithPathCleaner(removeUserIDFunc)))
package httpmetrics

import (
	"net/http"
	"time"

	advmetricsset "github.com/adventures-team/go-adv-metrics/set"
)

// Middleware is [net/http]-compatible middleware for tracking the following metrics:
//   - http_requests_total - total requests per endpoint (counter)
//   - http_request_duration_seconds - average request duration (histogram)
//   - http_requests_inflight - requests being served by an endpoint right now (gauge)
//
// Labels:
//   - method - an HTTP method
//   - path - an endpoint URI (see [WithPathCleaner])
//   - status - an HTTP status returned by an endpoint
//     (only the "http_requests_total" and "http_request_duration_seconds" metrics)
type Middleware struct {
	ms   advmetricsset.Set
	opt  Options
	next http.Handler
}

type statusRespWriter struct {
	http.ResponseWriter
	status int
}

var _ http.Handler = &Middleware{}

type OptFunc func(*Options)

type Options struct {
	cleanPath func(string) string
}

// WithPathCleaner sets an optional function for cleaning the request paths (req.URL.Path)
// before using it as a value for the "path" label.
//
// Common example is removing the user/order ID from a request path.
func WithPathCleaner(cleanPath func(string) string) OptFunc {
	return func(opt *Options) {
		opt.cleanPath = cleanPath
	}
}

// New returns the middleware using the provided [advmetricsset.Set] for metrics tracking.
//
// Supported options:
//   - [WithPathCleaner]
func New(ms advmetricsset.Set, opts ...OptFunc) func(http.Handler) http.Handler {
	var opt Options

	for _, f := range opts {
		f(&opt)
	}

	return func(next http.Handler) http.Handler {
		return &Middleware{
			ms:   ms,
			opt:  opt,
			next: next,
		}
	}
}

func (srw *statusRespWriter) Write(b []byte) (int, error) {
	if srw.status == 0 {
		srw.status = http.StatusOK // see [http.ResponseWriter.Write]
	}

	return srw.ResponseWriter.Write(b)
}

func (srw *statusRespWriter) WriteHeader(status int) {
	srw.status = status
	srw.ResponseWriter.WriteHeader(status)
}

func (mw *Middleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	srw := &statusRespWriter{ResponseWriter: w}

	path := r.URL.Path
	if mw.opt.cleanPath != nil {
		path = mw.opt.cleanPath(path)
	}

	inflight := mw.ms.Name("http_requests_inflight").Str("method", r.Method).Str("path", path).GetOrCreateGauge(nil)

	inflight.Inc()

	mw.next.ServeHTTP(srw, r)

	inflight.Dec()
	mw.ms.Name("http_requests_total").Str("method", r.Method).Str("path", path).Int("status", srw.status).GetOrCreateCounter().Inc()
	mw.ms.Name("http_request_duration_seconds").Str("method", r.Method).Str("path", path).Int("status", srw.status).GetOrCreateHistogram().UpdateDuration(start)
}
