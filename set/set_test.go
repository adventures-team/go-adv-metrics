package advmetricsset_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/VictoriaMetrics/metrics"
	"github.com/google/go-cmp/cmp"

	advmetrics "github.com/adventures-team/go-adv-metrics"
	set "github.com/adventures-team/go-adv-metrics/set"
)

func mockSet3(s Namer) {
	s.Name("counter").Str("label1", "foo").Int("label2", 123).Str("label3", "bar").GetOrCreateCounter().Inc()
	s.Name("histogram").Str("label1", "foo").Int("label2", 456).Str("label3", "baz").GetOrCreateHistogram().Update(2)
}

func mockSet5(s Namer) {
	s.Name("counter").Str("label1", "foo").Int("label2", 123).Str("label3", "bar").Uint64("label4", 18446744073709551615).Str("label5", "useshortervaluestobenchmarkthelogicandnotjustcopying").GetOrCreateCounter().Inc()
	s.Name("histogram").Str("label1", "foo").Int("label2", 456).Str("label3", "baz").Int64("label4", 1760358701).Str("label5", "").GetOrCreateHistogram().Update(2)
}

func mockSet3V(ms *metrics.Set, prefix string) {
	ms.GetOrCreateCounter(fmt.Sprintf(`%scounter{label1=%q,label2="%d",label3=%q}`, prefix, "foo", 123, "bar")).Inc()
	ms.GetOrCreateHistogram(fmt.Sprintf(`%shistogram{label1=%q,label2="%d",label3=%q}`, prefix, "foo", 456, "baz")).Update(2)
}

func mockSet5V(ms *metrics.Set, prefix string) {
	ms.GetOrCreateCounter(fmt.Sprintf(`%scounter{label1=%q,label2="%d",label3=%q,label4="%d",label5=%q}`, prefix, "foo", 123, "bar", uint64(18446744073709551615), "useshortervaluestobenchmarkthelogicandnotjustcopying")).Inc()
	ms.GetOrCreateHistogram(fmt.Sprintf(`%shistogram{label1=%q,label2="%d",label3=%q,label4="%d",label5=%q}`, prefix, "foo", 456, "baz", 1760358701, "")).Update(2)
}

func writeMetrics(pw advmetrics.PrometheusWriter) string {
	var sb strings.Builder
	pw.WritePrometheus(&sb)
	return sb.String()
}

type Namer interface {
	advmetrics.PrometheusWriter
	Name(string) set.Name
}

func TestSet(t *testing.T) {
	testNamer(t, set.New(), "")
}

func TestSetWithPrefix(t *testing.T) {
	testNamer(t, set.New().WithPrefix("test_"), "test_")
}

func testNamer(t *testing.T, advms Namer, prefix string) {
	mockSet3(advms)
	mockSet5(advms)
	advmsStr := writeMetrics(advms)

	vms := metrics.NewSet()
	mockSet3V(vms, prefix)
	mockSet5V(vms, prefix)
	vmsStr := writeMetrics(vms)

	if diff := cmp.Diff(vmsStr, advmsStr); diff != "" {
		t.Error("mismatch (-metrics.Set +advmetricsset):\n" + diff)
	}
}

func BenchmarkAdvSet3(b *testing.B) {
	ms := set.New().WithPrefix("test_")
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		mockSet3(ms)
	}
}

func BenchmarkAdvSet5(b *testing.B) {
	ms := set.New().WithPrefix("test_")
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		mockSet5(ms)
	}
}

func BenchmarkSprintfSet3(b *testing.B) {
	ms := metrics.NewSet()
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		mockSet3V(ms, "test_")
	}
}

func BenchmarkSprintfSet5(b *testing.B) {
	ms := metrics.NewSet()
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		mockSet5V(ms, "test_")
	}
}
