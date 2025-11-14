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

const pushCount = 10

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

type testWriter struct{}

func (testWriter) WritePrometheus(w io.Writer) {
	_, _ = w.Write([]byte("test_metric 123"))
}

var requiredMetrics = []string{
	"test_metric",   // user metric (testWriter)
	"go_goroutines", // WriteProcessMetrics
	// "process_open_fds", // WriteFDMetrics TODO uncomment when it will be implemented
}

type testHandler struct {
	mu   sync.Mutex
	errs []error
	reqs atomic.Int32
}

func (th *testHandler) appendErr(err error) {
	th.mu.Lock()
	defer th.mu.Unlock()

	th.errs = append(th.errs, err)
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

	_, _ = w.Write([]byte{})
}

// can't run tests in parallel because of global http.Transport hack,
// which is required because the metrics library can't use custom transport.

func TestPeriodicPush(t *testing.T) {
	testPush(t, time.Second, pushCount)
}

func TestFinalPush(t *testing.T) {
	testPush(t, 0, 1)
}

func testPush(t *testing.T, interval time.Duration, expectedCount int32) {
	err := os.Setenv(advmetrics.DefaultNamespaceEnv, "testnamespace")
	if err != nil {
		t.Fatal("os.Setenv:", err)
	}

	synctest.Test(t, func(t *testing.T) {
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

		conf.EXPECT().GetStringIfExists("/push_url").Return(pushURL, true)
		conf.EXPECT().GetDurationIfExists("/push_interval").Return(interval, true)
		conf.EXPECT().GetString("/namespace_env", advmetrics.DefaultNamespaceEnv).Return(advmetrics.DefaultNamespaceEnv)
		conf.EXPECT().GetString("/extra_labels", "").Return("")
		conf.EXPECT().GetBool("/write_system_metrics", false).AnyTimes().Return(true)

		if interval == 0 {
			conf.EXPECT().GetDuration("/push_timeout", advmetrics.DefaultPushTimeout).Return(advmetrics.DefaultPushTimeout)
		}

		push := advmetrics.NewPush(conf, "testjob", testWriter{})
		if err = push.Start(); err != nil {
			t.Fatal(err)
		}

		time.Sleep((pushCount + 1) * time.Second)

		if err = push.Stop(); err != nil {
			t.Fatal(err)
		}

		srv.Close()

		reqsGot := th.reqs.Load()
		if reqsGot != expectedCount {
			t.Errorf("got %d request, but %d was expected", reqsGot, expectedCount)
		}

		for _, err := range th.errs {
			t.Error(err)
		}
	})
}
