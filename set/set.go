// Package advmetricsset provides the [metrics.Set] wrappers [Set] and
// [SetWithPrefix] with metric name prefix support
// and high-level labels API, which is less error-prone and 2-3x faster than
// making label names with [fmt.Sprintf], which is commonly used along
// with the [metrics] package.
//
// # Note on prefixes
//
// The prefix support is intentionally implemented as the separate type [SetWithPrefix]
// to force developers to use non-prefixed metrics with infrastructure libraries.
//
// Consider some database client that collects connection pool metrics as "database_connections".
// Some developers may wish to collect their app metrics with the prefix "my_app_".
// But if the metrics set with this prefix is passed to the database client, connection pool
// metrics will be "myapp_database_connections", which may lead to serious mis-observability
// and eventually become the cause of service failures.
//
// That is why infrastructure libraries that interact with some inter-project/service/microservice
// services like databases or message brokers should accept [Set].
//
// When accepting both non-prefixed and prefixed metric sets is required, you can always
// declare such an interface and use it in your application:
//
//	 type Namer interface {
//	  advmetrics.PrometheusWriter
//	  Name(string) advmetricsset.Name
//	}
//
// # Example
//
//	ms := advmetricsset.New().WithPrefix("my_app_")
//	m, err := advmetrics.New(conf.Subtree("/victoria"), "my_app", ms)
//	// ...
//
//	err = m.Start()
//	// ...
//
//	ms.Name("metric_name").Str("string_label", "value").Int("int_label", 123).GetOrCreateCounter().Inc()
//
// # Design notes
//
// Approaches tried:
//   - bytes.Buffer (since it supports a capacity reuse via Reset(), unlike the strings.Builder, which Reset
//     method really resets the underlying storage) + sync.Pool. This is fast but may lead to very strange and
//     hard-to-diagnose errors if the Name is copied.
//   - strings.Builder + use preallocated max used buf len. Requires an extra allocation because of the strings.Builder
//     must not be copied.
//   - []byte + prealloc. Very fast, low allocations, predictable errors if the Name is copied.
//
// Note that "predictable errors" are really useless, since the underlying library panics if the metric
// name is spelled incorrectly.
//
// Unsafe code in name() is really safe and gc-friendly and is similar to [strings.Builder.String] method.
// The "chained-call" and "low-allocation-count" approaches are similar to Zerolog (which has the similar
// problem if it's Event type is copied).
//
// Benchmark provided can be used to compare these approaches with [fmt.Sprintf] and maybe other methods.
package advmetricsset

import (
	"io"
	"strconv"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/VictoriaMetrics/metrics"

	advmetrics "github.com/adventures-team/go-adv-metrics"
)

// MaxNameAlloc is initial name buffer allocation limit.
const MaxNameAlloc = 256

// Set wraps [metrics.Set]. Implements [advmetrics.PrometheusWriter] interface
// and can be used to publish metrics with [advmetrics] library.
type Set struct {
	ms *metrics.Set
}

// SetWithPrefix is the [Set] which [SetWithPrefix.Name] method prepends the
// prefix to each metric name.
//
// UnregisterAllMetrics and WritePrometheus are promoted from [Set].
type SetWithPrefix struct {
	Set
	prefix string
}

var (
	_ advmetrics.PrometheusWriter = &Set{}
	_ advmetrics.PrometheusWriter = &SetWithPrefix{}
)

// Name implements low allocation count metric name construction.
//
// You shouldn't copy Name (e.g., to store it in a variable to make
// two distinct names sharing a common prefix), this will lead to
// broken metric names. This library will not panic, but the underlying
// [metrics] package will panic when this broken name is used
// with its GetOrCreate.../New... methods.
type Name struct {
	ms  *metrics.Set
	buf []byte
}

// New makes a [Set] and its underlying [metrics.Set].
func New() Set {
	return Set{
		ms: metrics.NewSet(),
	}
}

// FromVictoriaSet makes a [Set] using specified [metrics.Set] as underlying metrics store.
func FromVictoriaSet(ms *metrics.Set) Set {
	return Set{
		ms: ms,
	}
}

// WithPrefix initializes the [SetWithPrefix] using the specified prefix.
//
// The prefix will be prepended to each metric name. There's no implicit "separator"
// (e.g., an underscore) between the prefix and the metric name. You should append
// it explicitly if it does matter.
func (s Set) WithPrefix(prefix string) *SetWithPrefix {
	return &SetWithPrefix{
		Set:    s,
		prefix: prefix,
	}
}

// WithPrefix creates a copy of the receiver with the supplied prefix appended to its prefix.
// Prefix is appended using a simple string concatenation.
func (s *SetWithPrefix) WithPrefix(prefix string) *SetWithPrefix {
	return &SetWithPrefix{
		Set:    s.Set,
		prefix: s.prefix + prefix,
	}
}

// WritePrometheus writes registered metrics in Prometheus format using the specified writer.
func (s Set) WritePrometheus(w io.Writer) {
	s.ms.WritePrometheus(w)
}

// UnregisterAllMetrics removes all metrics from the underlying [metrics.Set].
func (s Set) UnregisterAllMetrics() {
	s.ms.UnregisterAllMetrics()
}

var nameAlloc atomic.Int32

// Name initializes a name buffer with a prefix and a specified name.
//
// The initial allocation size is the maximum used name buffer length, but no more than 256 bytes.
func (s Set) Name(name string) Name {
	ret := Name{
		ms:  s.ms,
		buf: make([]byte, 0, int(nameAlloc.Load())),
	}

	ret.writeStr(name)

	return ret
}

// Name does the same as [Set.Name], but it puts the prefix in front of the supplied metric name.
func (s *SetWithPrefix) Name(name string) Name {
	ret := Name{
		ms:  s.ms,
		buf: make([]byte, 0, int(nameAlloc.Load())),
	}

	if s.prefix != "" {
		ret.writeStr(s.prefix)
	}

	ret.writeStr(name)

	return ret
}

// n isn't actually a pointer since *Name methods would be inlined
func (n *Name) writeStr(s string) {
	n.buf = append(n.buf, s...)
}

func (n *Name) writeChr(c byte) { // isn't a writeRune!
	n.buf = append(n.buf, c)
}

func (n *Name) appendLabel(label string) {
	l := len(n.buf)
	if l != 0 && n.buf[l-1] != ',' {
		n.writeChr('{')
	}

	n.writeStr(label)
	n.writeChr('=')
}

// Str appends a label with quoted value to a name.
func (n Name) Str(label, value string) Name {
	n.appendLabel(label)

	if strings.ContainsRune(value, '"') {
		n.buf = strconv.AppendQuote(n.buf, value) // is 11% slower than ContainsRune followed by append
		n.writeChr(',')
	} else {
		n.writeChr('"')
		n.writeStr(value)
		n.writeStr(`",`)
	}

	return n
}

// Int appends a label with an int value to a name.
func (n Name) Int(label string, i int) Name {
	n.appendLabel(label)
	n.writeChr('"')

	n.buf = strconv.AppendInt(n.buf, int64(i), 10)

	n.writeStr(`",`)

	return n
}

// Int64 appends a label with an int64 value to a name.
func (n Name) Int64(label string, i64 int64) Name {
	n.appendLabel(label)
	n.writeChr('"')

	n.buf = strconv.AppendInt(n.buf, i64, 10)

	n.writeStr(`",`)

	return n
}

// Uint64 appends a label with a uint64 value to a name.
func (n Name) Uint64(label string, u64 uint64) Name {
	n.appendLabel(label)
	n.writeChr('"')

	n.buf = strconv.AppendUint(n.buf, u64, 10)

	n.writeStr(`",`)

	return n
}

// Float appends a label with a float value to a name.
// A number is formatted with the 'f' format using the smallest number of
// digits necessary.
func (n Name) Float(label string, f float64) Name {
	n.appendLabel(label)
	n.writeChr('"')

	n.buf = strconv.AppendFloat(n.buf, f, 'f', -1, 64)

	n.writeStr(`",`)

	return n
}

func (n Name) name() string {
	l := len(n.buf)
	if l != 0 && n.buf[l-1] == ',' {
		n.buf[l-1] = '}'
	}

	if l > MaxNameAlloc {
		l = MaxNameAlloc
	}

	if int(nameAlloc.Load()) < l { // small non-atomicity is ok since nameAlloc is an advisory value
		nameAlloc.Store(int32(l))
	}

	return unsafe.String(unsafe.SliceData(n.buf), l) //nolint:gosec
}
