package kodi

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestListenForPlayer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		// two notifications back to back with no separator, one split across writes, and noise
		_, _ = c.Write([]byte(`{"jsonrpc":"2.0","method":"Player.OnPlay","params":{"data":{"item":{"type":"movie"}}}}{"jsonrpc":"2.0","method":"GUI.OnScreensaverActivated"}`))
		time.Sleep(20 * time.Millisecond)
		_, _ = c.Write([]byte(`{"jsonrpc":"2.0","meth`))
		time.Sleep(20 * time.Millisecond)
		_, _ = c.Write([]byte(`od":"Player.OnAVStart","params":{}}`))
		time.Sleep(50 * time.Millisecond)
		c.Close()
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	c := NewClient("127.0.0.1", "", "")
	var n atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = c.ListenForPlayer(ctx, port, func(note string) {
		if note == NotePlay || note == NoteAVStart {
			n.Add(1)
		}
	})
	if err == nil {
		t.Fatal("expected the dropped connection to end the listen")
	}
	if n.Load() != 2 {
		t.Fatalf("play notifications: %d", n.Load())
	}
	// cancelled: returns promptly
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln2.Close()
	go func() {
		c, err := ln2.Accept()
		if err == nil {
			time.Sleep(time.Second)
			c.Close()
		}
	}()
	_, port2, _ := net.SplitHostPort(ln2.Addr().String())
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel2() }()
	start := time.Now()
	_ = c.ListenForPlayer(ctx2, port2, func(string) {})
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("cancel didn't stop the listen")
	}
}
