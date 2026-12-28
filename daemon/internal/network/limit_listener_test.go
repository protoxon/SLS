package network

import (
	"net"
	"testing"
	"time"
)

func TestLimitListenerAcceptsUpToTheLimit(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := LimitListener(inner, 2, "test").(*limitListener)
	defer l.Close()

	var accepted []net.Conn
	for i := 0; i < 2; i++ {
		client, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		accepted = append(accepted, c)
	}

	_ = accepted[0].Close()
	_ = accepted[0].Close()
	if n := l.open.Load(); n != 1 {
		t.Fatalf("expected one open connection, got %d", n)
	}

	client, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	done := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		done <- c
	}()
	select {
	case c := <-done:
		_ = c.Close()
	case <-time.After(5 * time.Second):
		t.Fatal("expected a connection to be accepted after another was closed")
	}
}
