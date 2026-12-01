package pgxmetrics_test

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/adventures-team/go-adv-metrics/pgxmetrics"
	advmetricsset "github.com/adventures-team/go-adv-metrics/set"
)

const (
	database  = "app"
	localhost = "127.0.0.1"
)

// refusedDSN returns a connection string of an address where nothing listens.
func refusedDSN(t *testing.T) string {
	t.Helper()

	ln, err := net.Listen("tcp", localhost+":0")
	if err != nil {
		t.Fatal(err)
	}

	addr := ln.Addr().String()

	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	return "postgres://user@" + addr + "/" + database + "?sslmode=disable&connect_timeout=5"
}

// connectErrors returns the value written for pgx_connection_errors of the
// host, or "" when the set holds none.
func connectErrors(ms advmetricsset.Set, host string) string {
	var sb strings.Builder

	ms.WritePrometheus(&sb)

	prefix := `pgx_connection_errors{host="` + host + `",database="` + database + `"} `

	for _, line := range strings.Split(sb.String(), "\n") {
		if value, ok := strings.CutPrefix(line, prefix); ok {
			return value
		}
	}

	return ""
}

// pgx gives TraceConnectEnd no connection when the connect fails; the labels
// come from the configuration TraceConnectStart saw.
func TestTraceConnectEndWithoutConnection(t *testing.T) {
	cfg, err := pgx.ParseConfig("postgres://user@db.example:5432/" + database)
	if err != nil {
		t.Fatal(err)
	}

	ms := advmetricsset.New()
	tracer := pgxmetrics.New(ms)

	ctx := tracer.TraceConnectStart(t.Context(), pgx.TraceConnectStartData{ConnConfig: cfg})
	tracer.TraceConnectEnd(ctx, pgx.TraceConnectEndData{Err: errors.New("connection refused")})

	if got := connectErrors(ms, "db.example"); got != "1" {
		t.Errorf("pgx_connection_errors = %q, want 1", got)
	}
}

func TestConnectFailure(t *testing.T) {
	cfg, err := pgx.ParseConfig(refusedDSN(t))
	if err != nil {
		t.Fatal(err)
	}

	ms := advmetricsset.New()
	cfg.Tracer = pgxmetrics.New(ms)

	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err == nil {
		_ = conn.Close(t.Context())

		t.Fatal("connected to an address where nothing listens")
	}

	if got := connectErrors(ms, localhost); got != "1" {
		t.Errorf("pgx_connection_errors = %q, want 1", got)
	}
}

// A pool opens its connections in a goroutine of its own (puddle), where a
// panic of the tracer ends the process.
func TestPoolConnectFailure(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(refusedDSN(t))
	if err != nil {
		t.Fatal(err)
	}

	ms := advmetricsset.New()
	cfg.ConnConfig.Tracer = pgxmetrics.New(ms)

	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	defer pool.Close()

	if err := pool.Ping(t.Context()); err == nil {
		t.Fatal("pinged an address where nothing listens")
	}

	if got := connectErrors(ms, localhost); got == "" {
		t.Error("pgx_connection_errors was not counted")
	}
}
