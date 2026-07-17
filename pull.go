package advmetrics

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
)

// Pull implements [Metrics].
type Pull struct {
	baseMetrics
	srv *http.Server
}

// NewPull creates a [Pull] instance.
//
// Note that no labels are added to metrics automatically, unlike the push mode,
// since it's the scrape process (vmagent) responsibility.
func NewPull(conf OnlineConf, writer PrometheusWriter) *Pull {
	return &Pull{
		baseMetrics: baseMetrics{
			conf:   config{conf},
			writer: writer,
		},
	}
}

// Start starts an http server on /pull_bind_addr and handles the /pull_endpoint path.
// Any http method is supported.
func (p *Pull) Start() error {
	_, err := p.doStart()
	return err
}

func (p *Pull) doStart() (*http.Server, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.srv != nil {
		return nil, errors.New("advmetrics.Pull.Start: already started")
	}

	mux := http.NewServeMux()

	mux.HandleFunc(p.conf.getPullEndpoint(), func(w http.ResponseWriter, _ *http.Request) {
		p.writeMetrics(w)
	})

	p.srv = &http.Server{
		Addr:        p.conf.getPullBindAddr(),
		ReadTimeout: p.conf.getPullTimeout(),
		Handler:     mux,
	}

	go func() {
		err := p.srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("advmetrics server", "err", err)
		}
	}()

	return p.srv, nil
}

// StartCtx starts an http server on /pull_bind_addr and handles the /pull_endpoint path.
// Any http method is supported.
//
// When ctx is cancelled, the metrics service is stopped.
func (p *Pull) StartCtx(ctx context.Context) error {
	srv, err := p.doStart()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	srv.RegisterOnShutdown(cancel)

	go func() { //nolint:gosec
		<-ctx.Done()

		err := srv.Shutdown(context.Background())
		if err != nil {
			slog.Error("advmetrics server shutdown", "err", err)
		}
	}()

	return nil
}

// Stop stops an http server started by [Pull.Start] or [Pull.StartCtx].
func (p *Pull) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.srv == nil {
		return errors.New("advmetrics.Pull.Stop: not started")
	}

	err := p.srv.Shutdown(context.Background())

	p.srv = nil

	return err
}
