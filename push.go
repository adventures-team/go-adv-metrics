package advmetrics

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/VictoriaMetrics/metrics"
)

// Push implements [Metrics].
//
// These labels are added to each metric before pushing:
//   - job: the value of the job parameter (i.e. an application name)
//   - instance: the hostname (e.g. the dynamic pod name of a k8s deployment)
//   - namespace: the value of $NAMESPACE env var (use /namespace_env setting to override)
//   - a custom list of labels from the /extra_labels setting
type Push struct {
	baseMetrics
	wg       sync.WaitGroup
	cancel   context.CancelFunc
	job      string
	started  bool
	isHybrid bool // push interval defaults to 0 (not DefaultPushInterval as in regular push mode)
}

// NewPush creates a [Push] instance.
func NewPush(conf OnlineConf, job string, writer PrometheusWriter) *Push {
	return &Push{
		baseMetrics: baseMetrics{
			conf:   config{conf},
			writer: writer,
		},
		job: job,
	}
}

// Start starts the periodic push to /push_url if /push_interval is non-zero.
func (p *Push) Start() error {
	return p.StartCtx(context.Background())
}

// StartCtx starts the periodic push if /push_interval is non-zero.
// When ctx is cancelled, periodic push is stopped.
//
// If /push_interval is zero (i.e., periodic pushes are disabled),
// a final push isn't performed on context cancelation.
// Moreover, ctx isn't used at all, so there's no reason
// to use this method if you will never use periodic pushes.
// Use [Push.Stop] to send data when periodic pushes are disabled.
func (p *Push) StartCtx(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.started {
		return errors.New("advmetrics.Push.Start: already started")
	}

	pushInterval, isExplicit := p.conf.getPushInterval()
	if p.isHybrid && !isExplicit {
		pushInterval = 0
	}

	// if push interval is explicitly set to 0,
	// or when it isn't specified and the mode is set to hybrid,
	// only the final push during the application shutdown is performed.
	if pushInterval == 0 {
		p.started = true

		return nil
	}

	pushURL, pushOptions, err := p.getURIAndOptions()
	if err != nil {
		return err
	}

	pushOptions.WaitGroup = &p.wg
	ctx, cancel := context.WithCancel(ctx)

	if err := metrics.InitPushExtWithOptions(ctx, pushURL, pushInterval, p.writeMetrics, pushOptions); err != nil {
		cancel()
		return fmt.Errorf("advmetrics.Push.Start: failed to start: %w", err)
	}

	p.cancel = cancel
	p.started = true

	return nil
}

// Stop stops the periodic push if /push_interval is non-zero, and then performs
// the final push, so all pending data are pushed to the metrics server regardless
// of whether periodic pushes are enabled or not.
//
// Application should not exit before the Stop method returns
// to prevent metric data losses.
func (p *Push) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.started {
		return errors.New("advmetrics.Push.Stop: not started")
	}

	// The periodic push is stopped first, so the final push neither races
	// with a periodic one nor is cancelled together with it.
	if p.cancel != nil {
		p.cancel()
		p.wg.Wait()

		p.cancel = nil
	}

	if err := p.finalPush(); err != nil {
		return err // in the case of an error, the Push remains "started" and recurring Stop attempts may be performed
	}

	p.started = false

	return nil
}

func (p *Push) getURIAndOptions() (string, *metrics.PushOptions, error) {
	pushURL, err := p.conf.getPushURL()
	if err != nil {
		return "", nil, err
	}

	hostname, err := os.Hostname()
	if err != nil {
		return "", nil, fmt.Errorf("advmetrics.Push: failed to get hostname: %w", err)
	}

	labels := "job=" + strconv.Quote(p.job) + ",instance=" + strconv.Quote(hostname)

	if nsEnv := p.conf.getNamespaceEnv(); nsEnv != "" {
		if ns := os.Getenv(nsEnv); ns != "" {
			labels += ",namespace=" + strconv.Quote(ns)
		}
	}

	if extraLabels := p.conf.getExtraLabels(); extraLabels != "" {
		labels += "," + extraLabels
	}

	pushOptions := &metrics.PushOptions{
		ExtraLabels: labels,
		Method:      http.MethodPost, // the default GET request with a body is strange and non-standard
	}

	return pushURL, pushOptions, nil
}

func (p *Push) finalPush() error {
	pushURL, pushOptions, err := p.getURIAndOptions()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), p.conf.getPushTimeout())

	defer cancel()

	err = metrics.PushMetricsExt(ctx, pushURL, p.writeMetrics, pushOptions)
	if err != nil {
		return fmt.Errorf("advmetrics.Push.Stop: failed to push final metrics: %w", err)
	}

	return nil
}
