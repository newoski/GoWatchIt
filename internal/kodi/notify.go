package kodi

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strings"
	"time"
)

// NotifyPort is Kodi's JSON-RPC TCP port ("Allow remote control from applications on other systems"): Kodi pushes
// notifications there (Player.OnPlay, ...) the moment they happen, so playback is known without asking
const NotifyPort = "9090"

// Kodi's player notifications
const (
	NotePlay    = "Player.OnPlay"
	NoteAVStart = "Player.OnAVStart"
	NotePause   = "Player.OnPause"
	NoteResume  = "Player.OnResume"
	NoteStop    = "Player.OnStop"
)

// ListenForPlayer connects to Kodi's notification port and calls on with each player notification's name
// (Player.OnPlay, Player.OnPause, Player.OnStop, ...), until ctx ends or the connection drops (the error says
// which). on must not block.
func (c *Client) ListenForPlayer(ctx context.Context, port string, on func(note string)) error {
	if port == "" {
		port = NotifyPort
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return err
	}
	d := net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	dec := json.NewDecoder(bufio.NewReader(conn)) // Kodi sends JSON objects back to back, with no separator
	for {
		var m struct {
			Method string `json:"method"`
		}
		if err := dec.Decode(&m); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if strings.HasPrefix(m.Method, "Player.") {
			on(m.Method)
		}
	}
}
