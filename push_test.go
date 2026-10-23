package advmetrics_test

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.uber.org/mock/gomock"

	advmetrics "github.com/adventures-team/go-adv-metrics"
	mockonlineconf "github.com/adventures-team/go-adv-metrics/internal/test/mock/onlineconf"
)

const (
	pushCount  = 10
	testMetric = "test_metric" // the metric written by testWriter
)

type fakeListener struct {
	connChan chan net.Conn
}

func newFakeListener() fakeListener {
	return fakeListener{
		connChan: make(chan net.Conn),
	}
}

func (fl fakeListener) transport() *http.Transport {
	return &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return fl.connect(), nil
		},
	}
}

func (fl fakeListener) connect() net.Conn {
	srv, cli := net.Pipe()
	fl.connChan <- srv
	return cli
}

func (fl fakeListener) Accept() (net.Conn, error) {
	conn, ok := <-fl.connChan
	if !ok {
		return nil, errors.New("fakeListener is closed")
	}

	return conn, nil
}

func (fl fakeListener) Close() error {
	defer func() {
		_ = recover() // suppress "close of closed channel" panic
	}()

	close(fl.connChan) // further "connect" attempts will panic

	return nil
}

func (fakeListener) Addr() net.Addr {
	return &net.TCPAddr{
		IP:   net.IP{127, 0, 0, 1},
		Port: 1234,
	}
}

type testWriter struct {
	value atomic.Int64
}

func (tw *testWriter) WritePrometheus(w io.Writer) {
	_, _ = fmt.Fprintf(w, testMetric+" %d", tw.value.Load())
}

var requiredMetrics = []string{
	testMetric,      // user metric (testWriter)
	"go_goroutines", // WriteProcessMetrics
	// "process_open_fds", // WriteFDMetrics TODO uncomment when it will be implemented
}

type testHandler struct {
	mu        sync.Mutex
	errs      []error
	lastValue string // test_metric value from the last successfully handled request
	reqs      atomic.Int32
}

func (th *testHandler) appendErr(err error) {
	th.mu.Lock()
	defer th.mu.Unlock()

	th.errs = append(th.errs, err)
}

func (th *testHandler) setLastValue(value string) {
	th.mu.Lock()
	defer th.mu.Unlock()

	th.lastValue = value
}

func (th *testHandler) getLastValue() string {
	th.mu.Lock()
	defer th.mu.Unlock()

	return th.lastValue
}

func (th *testHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	th.reqs.Add(1)

	hostname, err := os.Hostname()
	if err != nil {
		th.appendErr(fmt.Errorf("error getting hostname: %w", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	instanceLabel := "instance=" + strconv.Quote(hostname)

	if r.Method != http.MethodPost {
		th.appendErr(errors.New("got " + r.Method + " request, but " + http.MethodPost + " was expected"))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if r.URL.Path != "/push" {
		th.appendErr(errors.New("got " + r.URL.Path + " path, but /push was expected"))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	bodyReader := io.Reader(r.Body)
	if r.Header.Get("Content-Encoding") == "gzip" {
		rd, err := gzip.NewReader(bodyReader)
		if err != nil {
			th.appendErr(fmt.Errorf("gzip.NewReader: %w", err))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		bodyReader = rd
	}

	metricsWanted := make(map[string]struct{}, len(requiredMetrics))
	for _, metric := range requiredMetrics {
		metricsWanted[metric] = struct{}{}
	}

	var testMetricValue string

	sc := bufio.NewScanner(bodyReader)
	for sc.Scan() {
		ln := sc.Text()
		metric, labels, ok := strings.Cut(ln, "{")

		if !ok {
			th.appendErr(errors.New("metric line lacks any label: " + ln))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		delete(metricsWanted, metric)

		if metric == testMetric {
			_, testMetricValue, _ = strings.Cut(labels, "} ")
		}

		if !strings.Contains(labels, instanceLabel) {
			th.appendErr(errors.New("metric line lacks an instance label: " + ln))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		if !strings.Contains(labels, `job="testjob"`) {
			th.appendErr(errors.New("metric line lacks a job label: " + ln))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		if !strings.Contains(labels, `namespace="testnamespace"`) {
			th.appendErr(errors.New("metric line lacks a namespace label: " + ln))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}

	if err = sc.Err(); err != nil {
		th.appendErr(fmt.Errorf("scan body: %w", err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if len(metricsWanted) != 0 {
		th.appendErr(fmt.Errorf("missing expected metrics: %v", metricsWanted))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	th.setLastValue(testMetricValue)

	_, _ = w.Write([]byte{})
}

// can't run tests in parallel because of global http.Transport hack,
// which is required because the metrics library can't use custom transport.

const (
	initialValue = 123
	finalValue   = 456
)

type pushTest struct {
	push   *advmetrics.Push
	writer *testWriter
	th     *testHandler
	srv    *httptest.Server
}

// startPush starts the test metrics server and the Push with the specified /push_interval.
// Must be called inside a synctest bubble.
func startPush(t *testing.T, interval time.Duration) *pushTest {
	t.Helper()

	conf := mockonlineconf.NewMockOnlineConf(gomock.NewController(t))
	th := &testHandler{}
	srv := httptest.NewUnstartedServer(th)
	fl := newFakeListener()
	srv.Listener = fl
	http.DefaultTransport = fl.transport()

	srv.Start()

	pushURL, err := url.JoinPath(srv.URL, "push")
	if err != nil {
		t.Fatal("url.JoinPath", srv.URL, err)
	}

	conf.EXPECT().GetDurationIfExists("/push_interval").Return(interval, true)
	// the push URL and labels are read on Start (periodic push only) and on Stop (final push)
	conf.EXPECT().GetStringIfExists("/push_url").Return(pushURL, true).MinTimes(1)
	conf.EXPECT().GetString("/namespace_env", advmetrics.DefaultNamespaceEnv).Return(advmetrics.DefaultNamespaceEnv).MinTimes(1)
	conf.EXPECT().GetString("/extra_labels", "").Return("").MinTimes(1)
	conf.EXPECT().GetDuration("/push_timeout", advmetrics.DefaultPushTimeout).Return(advmetrics.DefaultPushTimeout)
	conf.EXPECT().GetBool("/write_system_metrics", false).AnyTimes().Return(true)

	writer := &testWriter{}
	writer.value.Store(initialValue)

	push := advmetrics.NewPush(conf, "testjob", writer)
	if err = push.Start(); err != nil {
		t.Fatal(err)
	}

	return &pushTest{
		push:   push,
		writer: writer,
		th:     th,
		srv:    srv,
	}
}

// stop stops the Push and the test server, and reports the errors recorded by the handler.
func (pt *pushTest) stop(t *testing.T) {
	t.Helper()

	if err := pt.push.Stop(); err != nil {
		t.Fatal(err)
	}

	pt.srv.Close()

	for _, err := range pt.th.errs {
		t.Error(err)
	}
}

func TestPeriodicPush(t *testing.T) {
	testPush(t, time.Second, pushCount+1) // pushCount periodic pushes plus the final push on Stop
}

func TestFinalPush(t *testing.T) {
	testPush(t, 0, 1)
}

func testPush(t *testing.T, interval time.Duration, expectedCount int32) {
	t.Setenv(advmetrics.DefaultNamespaceEnv, "testnamespace")

	synctest.Test(t, func(t *testing.T) {
		pt := startPush(t, interval)

		// Stop in the middle of an interval, so the final push can't coincide with a periodic one.
		time.Sleep(pushCount*time.Second + time.Second/2)

		pt.stop(t)

		if reqsGot := pt.th.reqs.Load(); reqsGot != expectedCount {
			t.Errorf("got %d requests, but %d were expected", reqsGot, expectedCount)
		}
	})
}

// TestNoLossOnShutdown ensures that a metric updated after the last periodic push
// is delivered by Stop, i.e. before the application exits.
func TestNoLossOnShutdown(t *testing.T) {
	tests := []struct {
		name     string
		interval time.Duration
		reqs     int32 // periodic pushes performed before Stop plus the final push
	}{
		{name: "periodic", interval: time.Second, reqs: 3},
		{name: "final only", interval: 0, reqs: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(advmetrics.DefaultNamespaceEnv, "testnamespace")

			synctest.Test(t, func(t *testing.T) {
				pt := startPush(t, tt.interval)

				time.Sleep(2*time.Second + time.Second/2) // two periodic pushes with initialValue, if enabled

				if got := pt.th.getLastValue(); tt.interval != 0 && got != strconv.Itoa(initialValue) {
					t.Fatalf("periodic push delivered test_metric %q, but %d was expected", got, initialValue)
				}

				pt.writer.value.Store(finalValue) // updated after the last periodic push

				pt.stop(t)

				if got := pt.th.getLastValue(); got != strconv.Itoa(finalValue) {
					t.Errorf("Stop delivered test_metric %q, but %d was expected", got, finalValue)
				}

				if reqsGot := pt.th.reqs.Load(); reqsGot != tt.reqs {
					t.Errorf("got %d requests, but %d were expected", reqsGot, tt.reqs)
				}
			})
		})
	}
}
