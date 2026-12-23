package resources

import (
	"context"
	"net"
	"testing"
	"time"
)

// A database host that takes the connection and never answers holds a
// service for connectTimeout at most, and lets it stop: closing a pool
// waits for the connection being made.
func TestAHostThatNeverAnswersIsGivenUpOn(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	dsn := "postgres://u:p@" + silent.Addr().String() + "/db"

	pool, err := OpenMonitor(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	pool.Ping(ctx) // the attempt goes on behind the caller that gave up
	closed := make(chan struct{})
	go func() { pool.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(connectTimeout + 3*time.Second):
		t.Fatalf("the pool is still closing after %s", connectTimeout+3*time.Second)
	}
}

// connect_timeout in the connection string is the operator's.
func TestTheOperatorsConnectTimeoutWins(t *testing.T) {
	for dsn, want := range map[string]time.Duration{
		"postgres://u:p@h/db":                    connectTimeout,
		"postgres://u:p@h/db?connect_timeout=40": 40 * time.Second,
	} {
		cfg, err := ParseConfig(dsn)
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.ConnConfig.ConnectTimeout; got != want {
			t.Errorf("%s: ConnectTimeout = %s, want %s", dsn, got, want)
		}
	}
}
