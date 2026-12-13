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
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Client talks to one Kodi
type Client struct {
	URL      string // e.g. http://192.168.50.234:8080
	User     string
	Password string
	HTTP     *http.Client
}

// DefaultPort is Kodi's web server port out of the box
const DefaultPort = "8080"

// NewClient for Kodi at host[:port] or a full URL; port 8080 when none is given
func NewClient(address, user, password string) *Client {
	return NewClientWith(address, user, password, "", 0)
}

// NewClientWith is NewClient with the port to use when the address has none, and the request timeout
// (blank / 0 = 8080 and 4 s)
func NewClientWith(address, user, password, port string, timeout time.Duration) *Client {
	if strings.TrimSpace(port) == "" {
		port = DefaultPort
	}
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	raw := strings.TrimSpace(address)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	base := strings.TrimRight(raw, "/")
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		if u.Port() == "" {
			u.Host = net.JoinHostPort(u.Hostname(), strings.TrimSpace(port))
		}
		base = strings.TrimRight(u.String(), "/")
	}
	return &Client{URL: base, User: user, Password: password, HTTP: &http.Client{Timeout: timeout}}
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
	Speed   float64 // 0 = paused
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
		Speed   float64       `json:"speed"`
	}
	if err := c.call(ctx, "Player.GetProperties", map[string]any{"playerid": id, "properties": []string{"currentaudiostream", "audiostreams", "speed"}}, &props); err != nil {
		return Playing{}, err
	}
	var item struct {
		Item struct {
			File string `json:"file"`
		} `json:"item"`
	}
	_ = c.call(ctx, "Player.GetItem", map[string]any{"playerid": id, "properties": []string{"file"}}, &item)
	return Playing{File: item.Item.File, Current: props.Current, Streams: props.Streams, Speed: props.Speed}, nil
}

// startupPolls: how long a watch waits for Kodi to start playing before giving up
const startupPolls = 6

// Watcher follows a playing title in Kodi. It reports track switches (a new track that holds for `confirm` polls
// in a row) and, as a backstop for webhooks Plex doesn't send, a resume after a pause and a stop. A failed poll
// changes nothing (Kodi not answering means: leave the BEQ alone).
type Watcher struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	paused atomic.Bool
}

// WatchOptions for StartWith
type WatchOptions struct {
	Start          int           // Kodi's track index when the watch starts (-1 = not known yet)
	Tracks         int           // audio tracks Plex lists (0 = don't check); switches are ignored when Kodi's differ
	Every          time.Duration // time between polls
	Confirm        int           // polls a new track must hold before OnSwitch
	FollowSwitches bool
	OnSwitch       func(index int)
	// OnResume: Kodi has been playing again for backstopPolls polls after a pause (SetPaused) and no resume
	// webhook has replaced this watch. index is Kodi's track, or -1 if it can't be mapped to Plex's.
	OnResume func(index int)
	// OnStop: Kodi has reported nothing playing for backstopPolls polls in a row after playing, and no stop
	// webhook has ended this watch. The watch ends after it.
	OnStop func()
	// OnPause: Kodi has been paused for backstopPolls polls and backstopWait, and no pause webhook (SetPaused)
	// came. The watch then counts as paused: Kodi playing again calls OnResume.
	OnPause func()
}

// backstopPolls and backstopWait: a resume or stop must hold for this many polls in a row and this long before the
// backstop acts; Plex's webhook normally arrives within a second or two and ends this watch first
const backstopPolls = 2

var backstopWait = 6 * time.Second

// Start begins watching track switches from the given track index (see StartWith)
func (w *Watcher) Start(c *Client, start, tracks int, every time.Duration, confirm int, onSwitch func(index int)) {
	w.StartWith(c, WatchOptions{Start: start, Tracks: tracks, Every: every, Confirm: confirm, FollowSwitches: true, OnSwitch: onSwitch})
}

// SetPaused marks the title as paused by Plex's pause webhook: track switches aren't followed while paused, and
// Kodi playing again without a resume webhook calls OnResume
func (w *Watcher) SetPaused(p bool) { w.paused.Store(p) }

// StartWith begins a watch, replacing any watch already running. The watch ends when Kodi stops playing or starts
// playing a different file than the one playing at the first answer. Kodi saying nothing is playing ends the watch
// once it has seen the file playing (after OnStop), or after startupPolls polls (playback that never started).
func (w *Watcher) StartWith(c *Client, o WatchOptions) {
	if o.Every <= 0 {
		o.Every = 5 * time.Second
	}
	if o.Confirm < 1 {
		o.Confirm = 1
	}
	w.Stop()
	w.paused.Store(false)
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	go func() {
		current, candidate, seen := o.Start, -1, 0
		file := ""
		playing, polls, gone, back, still := false, 0, 0, 0, 0
		var goneSince, backSince, stillSince time.Time
		held := func(n int, since time.Time) bool { return n >= backstopPolls && time.Since(since) >= backstopWait }
		t := time.NewTicker(o.Every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			pctx, pcancel := context.WithTimeout(ctx, o.Every)
			p, err := c.NowPlaying(pctx)
			pcancel()
			polls++
			if errors.Is(err, ErrNothingPlaying) {
				if !playing {
					if polls >= startupPolls {
						return
					}
					continue
				}
				if gone++; gone == 1 {
					goneSince = time.Now()
				}
				if o.OnStop != nil && !held(gone, goneSince) {
					continue
				}
				if o.OnStop != nil && ctx.Err() == nil {
					o.OnStop()
				}
				return
			}
			if err != nil {
				continue
			}
			gone = 0
			playing = true
			if file == "" {
				file = p.File
			} else if p.File != "" && p.File != file {
				return // a different title is playing now; its own play event starts a new watch
			}
			lined := o.Tracks <= 0 || len(p.Streams) == 0 || len(p.Streams) == o.Tracks
			if w.paused.Load() {
				if p.Speed == 0 {
					back = 0
					continue
				}
				if back++; back == 1 {
					backSince = time.Now()
				}
				if !held(back, backSince) {
					continue
				}
				back = 0
				w.paused.Store(false)
				idx := -1
				if lined {
					idx = p.Current.Index
					current, candidate, seen = idx, -1, 0
				}
				if o.OnResume != nil && ctx.Err() == nil {
					o.OnResume(idx)
				}
				continue
			}
			if p.Speed == 0 && o.OnPause != nil {
				// paused in Kodi and Plex hasn't said so: after the same wait as a missed resume or stop
				if still++; still == 1 {
					stillSince = time.Now()
				}
				if held(still, stillSince) && !w.paused.Load() {
					still, back = 0, 0
					w.paused.Store(true)
					if ctx.Err() == nil {
						o.OnPause()
					}
				}
				continue
			}
			still = 0
			if !o.FollowSwitches || o.OnSwitch == nil || !lined {
				continue // not following switches, or Kodi's track list doesn't line up with Plex's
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
			if candidate >= 0 && seen >= o.Confirm {
				current, candidate, seen = idx, -1, 0
				if ctx.Err() == nil {
					o.OnSwitch(idx)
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
