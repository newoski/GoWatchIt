// Package kodi asks Kodi (JSON-RPC over HTTP) which audio track is playing. With PlexKodiConnect, Kodi chooses
// the track and Plex never hears about a switch, so Kodi is the only reliable answer to "which track?".
package kodi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Client talks to one Kodi
type Client struct {
	URL      string // e.g. http://192.168.50.234:8080
	User     string
	Password string
	HTTP     *http.Client
}

// NewClient for Kodi at host[:port] or a full URL; port 8080 when none is given
func NewClient(address, user, password string) *Client {
	u := strings.TrimSpace(address)
	if !strings.Contains(u, "://") {
		u = "http://" + u
	}
	if !strings.Contains(strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://"), ":") {
		u += ":8080"
	}
	return &Client{URL: strings.TrimRight(u, "/"), User: user, Password: password, HTTP: &http.Client{Timeout: 4 * time.Second}}
}

// AudioStream as Kodi reports it
type AudioStream struct {
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Channels int    `json:"channels"`
	Language string `json:"language"`
	Name     string `json:"name"`
}

// Playing is what Kodi is playing
type Playing struct {
	File    string
	Current AudioStream
	Streams []AudioStream
}

// ErrNothingPlaying when Kodi has no active video player
var ErrNothingPlaying = errors.New("kodi: nothing is playing")

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/jsonrpc", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.User != "" || c.Password != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.User+":"+c.Password)))
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("kodi: %w", err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("kodi: HTTP %d", res.StatusCode)
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return fmt.Errorf("kodi: %w", err)
	}
	if env.Error != nil {
		return fmt.Errorf("kodi: %s", env.Error.Message)
	}
	return json.Unmarshal(env.Result, out)
}

// NowPlaying returns the playing video and its audio tracks
func (c *Client) NowPlaying(ctx context.Context) (Playing, error) {
	var players []struct {
		PlayerID int    `json:"playerid"`
		Type     string `json:"type"`
	}
	if err := c.call(ctx, "Player.GetActivePlayers", map[string]any{}, &players); err != nil {
		return Playing{}, err
	}
	id := -1
	for _, p := range players {
		if p.Type == "video" {
			id = p.PlayerID
		}
	}
	if id < 0 {
		return Playing{}, ErrNothingPlaying
	}
	var props struct {
		Current AudioStream   `json:"currentaudiostream"`
		Streams []AudioStream `json:"audiostreams"`
	}
	if err := c.call(ctx, "Player.GetProperties", map[string]any{"playerid": id, "properties": []string{"currentaudiostream", "audiostreams"}}, &props); err != nil {
		return Playing{}, err
	}
	var item struct {
		Item struct {
			File string `json:"file"`
		} `json:"item"`
	}
	_ = c.call(ctx, "Player.GetItem", map[string]any{"playerid": id, "properties": []string{"file"}}, &item)
	return Playing{File: item.Item.File, Current: props.Current, Streams: props.Streams}, nil
}

// Watcher follows track switches: it polls Kodi and calls onSwitch once a new track has held for `confirm`
// polls in a row. A failed poll changes nothing (Kodi not answering means: leave the BEQ alone).
type Watcher struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

// Start begins watching from the given track index, replacing any watch already running
func (w *Watcher) Start(c *Client, start int, every time.Duration, confirm int, onSwitch func(index int)) {
	w.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	go func() {
		current, candidate, seen := start, -1, 0
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			pctx, pcancel := context.WithTimeout(ctx, every)
			p, err := c.NowPlaying(pctx)
			pcancel()
			if errors.Is(err, ErrNothingPlaying) {
				return
			}
			if err != nil {
				continue
			}
			idx := p.Current.Index
			switch {
			case idx == current:
				candidate, seen = -1, 0
			case idx == candidate:
				seen++
			default:
				candidate, seen = idx, 1
			}
			if candidate >= 0 && seen >= confirm {
				current, candidate, seen = idx, -1, 0
				if ctx.Err() == nil {
					onSwitch(idx)
				}
			}
		}
	}()
}

// Stop ends the watch, if any
func (w *Watcher) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
}
