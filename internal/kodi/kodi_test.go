package kodi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeKodi answers like Owen's Kodi did for Wakanda Forever (Dec 11 2026): track 0 AC3 stereo, track 1 TrueHD Atmos
func fakeKodi(t *testing.T, current *atomic.Int32, playing *atomic.Bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "Player.GetActivePlayers":
			if playing.Load() {
				result = []map[string]any{{"playerid": 1, "type": "video"}}
			} else {
				result = []any{}
			}
		case "Player.GetProperties":
			streams := []map[string]any{
				{"index": 0, "codec": "ac3", "channels": 2, "language": "en", "name": "Stereo"},
				{"index": 1, "codec": "truehd_atmos", "channels": 8, "language": "en", "name": "Surround 7.1"},
			}
			result = map[string]any{"currentaudiostream": streams[current.Load()], "audiostreams": streams}
		case "Player.GetItem":
			result = map[string]any{"item": map[string]any{"file": "nfs://Tower/mnt/user/Movies/Wakanda.mkv"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
}

func TestNowPlaying(t *testing.T) {
	var cur atomic.Int32
	var playing atomic.Bool
	cur.Store(1)
	playing.Store(true)
	srv := fakeKodi(t, &cur, &playing)
	defer srv.Close()
	c := NewClient(srv.URL, "", "")
	p, err := c.NowPlaying(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Current.Index != 1 || p.Current.Codec != "truehd_atmos" || len(p.Streams) != 2 {
		t.Fatalf("%+v", p)
	}
	playing.Store(false)
	if _, err := c.NowPlaying(context.Background()); err != ErrNothingPlaying {
		t.Fatalf("want ErrNothingPlaying, got %v", err)
	}
}

func TestNewClientAddress(t *testing.T) {
	if c := NewClient("192.168.50.234", "", ""); c.URL != "http://192.168.50.234:8080" {
		t.Fatal(c.URL)
	}
	if c := NewClient("http://kodi:9090/", "", ""); c.URL != "http://kodi:9090" {
		t.Fatal(c.URL)
	}
}

func TestWatcherNeedsTwoPolls(t *testing.T) {
	var cur atomic.Int32
	var playing atomic.Bool
	cur.Store(1)
	playing.Store(true)
	srv := fakeKodi(t, &cur, &playing)
	defer srv.Close()

	var mu sync.Mutex
	got := []int{}
	w := &Watcher{}
	w.Start(NewClient(srv.URL, "", ""), 1, 0, 20*time.Millisecond, 2, func(i int) {
		mu.Lock()
		got = append(got, i)
		mu.Unlock()
	})
	defer w.Stop()

	time.Sleep(70 * time.Millisecond) // no switch: nothing
	cur.Store(0)                      // switch to stereo
	time.Sleep(120 * time.Millisecond)
	cur.Store(1) // and back
	time.Sleep(120 * time.Millisecond)
	w.Stop()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("switches %v, want [0 1]", got)
	}
}

func TestNewClientAddresses(t *testing.T) {
	cases := []struct{ addr, port, want string }{
		{"192.168.50.234", "", "http://192.168.50.234:8080"},
		{"192.168.50.234", "9090", "http://192.168.50.234:9090"},
		{"192.168.50.234:8081", "9090", "http://192.168.50.234:8081"},
		{"http://shield.local", "", "http://shield.local:8080"},
		{"https://shield.local:8443/", "", "https://shield.local:8443"},
		{"http://shield.local/kodi", "", "http://shield.local:8080/kodi"},
		{" 10.0.0.5 ", "", "http://10.0.0.5:8080"},
	}
	for _, c := range cases {
		if got := NewClientWith(c.addr, "", "", c.port, 0).URL; got != c.want {
			t.Errorf("%q port %q: %s, want %s", c.addr, c.port, got, c.want)
		}
	}
}

// a different file starting in Kodi ends the watch: its track numbers belong to another title
func TestWatcherStopsOnNewFile(t *testing.T) {
	var file atomic.Value
	file.Store("smb://tower/a.mkv")
	var current atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "Player.GetActivePlayers":
			result = []map[string]any{{"playerid": 1, "type": "video"}}
		case "Player.GetProperties":
			s := []map[string]any{{"index": 0}, {"index": 1}}
			result = map[string]any{"currentaudiostream": s[current.Load()], "audiostreams": s}
		case "Player.GetItem":
			result = map[string]any{"item": map[string]any{"file": file.Load()}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	}))
	defer srv.Close()
	var calls atomic.Int32
	var w Watcher
	w.Start(NewClient(srv.URL, "", ""), 0, 2, 20*time.Millisecond, 2, func(int) { calls.Add(1) })
	defer w.Stop()
	time.Sleep(60 * time.Millisecond)
	file.Store("smb://tower/b.mkv")
	current.Store(1)
	time.Sleep(200 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("switch reported for a different file: %d", calls.Load())
	}
}

// a Kodi whose state the test sets: playing or not, paused or not, which track, how many tracks
type kodiState struct {
	playing, paused atomic.Bool
	current         atomic.Int32
	streams         atomic.Int32
}

func stateKodi(t *testing.T, st *kodiState) *httptest.Server {
	t.Helper()
	old := backstopWait
	backstopWait = 30 * time.Millisecond
	t.Cleanup(func() { backstopWait = old })
	st.streams.Store(2)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "Player.GetActivePlayers":
			result = []map[string]any{}
			if st.playing.Load() {
				result = []map[string]any{{"playerid": 1, "type": "video"}}
			}
		case "Player.GetProperties":
			s := []map[string]any{}
			for i := 0; i < int(st.streams.Load()); i++ {
				s = append(s, map[string]any{"index": i})
			}
			speed := 1
			if st.paused.Load() {
				speed = 0
			}
			result = map[string]any{"currentaudiostream": s[st.current.Load()], "audiostreams": s, "speed": speed}
		case "Player.GetItem":
			result = map[string]any{"item": map[string]any{"file": "smb://tower/a.mkv"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	}))
}

func TestBackstopResumeAndStop(t *testing.T) {
	st := &kodiState{}
	st.playing.Store(true)
	srv := stateKodi(t, st)
	defer srv.Close()
	var resumed, stopped, switched atomic.Int32
	var lastIdx atomic.Int32
	w := &Watcher{}
	w.StartWith(NewClient(srv.URL, "", ""), WatchOptions{Start: 0, Tracks: 2, Every: 20 * time.Millisecond, Confirm: 2, FollowSwitches: true,
		OnSwitch: func(int) { switched.Add(1) }, OnResume: func(i int) { lastIdx.Store(int32(i)); resumed.Add(1) }, OnStop: func() { stopped.Add(1) }})
	defer w.Stop()

	// Plex's pause webhook: paused; Kodi paused, then switched to track 2 while paused, then playing again with no
	// resume webhook -> one OnResume with Kodi's track, no switch while paused
	st.paused.Store(true)
	w.SetPaused(true)
	time.Sleep(60 * time.Millisecond)
	st.current.Store(1)
	time.Sleep(60 * time.Millisecond)
	if resumed.Load() != 0 || switched.Load() != 0 {
		t.Fatalf("while paused: resumed %d, switched %d", resumed.Load(), switched.Load())
	}
	st.paused.Store(false)
	time.Sleep(120 * time.Millisecond)
	if resumed.Load() != 1 || lastIdx.Load() != 1 || switched.Load() != 0 {
		t.Fatalf("after Kodi resumed: resumed %d (track %d), switched %d", resumed.Load(), lastIdx.Load(), switched.Load())
	}
	// Kodi stops with no stop webhook -> one OnStop, and the watch ends
	st.playing.Store(false)
	time.Sleep(150 * time.Millisecond)
	if stopped.Load() != 1 {
		t.Fatalf("after Kodi stopped: stopped %d", stopped.Load())
	}
	st.playing.Store(true)
	time.Sleep(80 * time.Millisecond)
	if stopped.Load() != 1 || resumed.Load() != 1 {
		t.Fatalf("watch should have ended: stopped %d resumed %d", stopped.Load(), resumed.Load())
	}
}

func TestBackstopWebhookFirst(t *testing.T) {
	st := &kodiState{}
	st.playing.Store(true)
	srv := stateKodi(t, st)
	defer srv.Close()
	var calls atomic.Int32
	w := &Watcher{}
	o := WatchOptions{Start: 0, Tracks: 2, Every: 20 * time.Millisecond, Confirm: 2,
		OnResume: func(int) { calls.Add(1) }, OnStop: func() { calls.Add(1) }}
	w.StartWith(NewClient(srv.URL, "", ""), o)
	st.paused.Store(true)
	w.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	st.paused.Store(false)
	w.Stop() // the resume webhook arrives: Play replaces the watch before the backstop's second poll
	time.Sleep(100 * time.Millisecond)
	w.StartWith(NewClient(srv.URL, "", ""), o)
	time.Sleep(50 * time.Millisecond)
	st.playing.Store(false)
	w.Stop() // the stop webhook ends the watch
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("backstop acted although the webhooks arrived: %d", calls.Load())
	}
}

func TestBackstopTracksDontLineUp(t *testing.T) {
	st := &kodiState{}
	st.playing.Store(true)
	srv := stateKodi(t, st)
	defer srv.Close()
	st.streams.Store(3) // Kodi lists 3 tracks, Plex 2: switches can't be followed, the backstop still works
	var idx atomic.Int32
	idx.Store(99)
	var switched atomic.Int32
	w := &Watcher{}
	w.StartWith(NewClient(srv.URL, "", ""), WatchOptions{Start: -1, Tracks: 2, Every: 20 * time.Millisecond, Confirm: 1,
		OnSwitch: func(int) { switched.Add(1) }, OnResume: func(i int) { idx.Store(int32(i)) }})
	defer w.Stop()
	st.current.Store(2)
	time.Sleep(60 * time.Millisecond)
	st.paused.Store(true)
	w.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	st.paused.Store(false)
	time.Sleep(100 * time.Millisecond)
	if idx.Load() != -1 || switched.Load() != 0 {
		t.Fatalf("resume index %d (want -1), switched %d", idx.Load(), switched.Load())
	}
}

// the resume webhook arrives (SetPaused(false) at once, before GoWatchIt handles it): no backstop resume
func TestBackstopStandsDownOnWebhook(t *testing.T) {
	st := &kodiState{}
	st.playing.Store(true)
	srv := stateKodi(t, st)
	defer srv.Close()
	var calls atomic.Int32
	w := &Watcher{}
	w.StartWith(NewClient(srv.URL, "", ""), WatchOptions{Start: 0, Tracks: 2, Every: 20 * time.Millisecond, Confirm: 2,
		OnResume: func(int) { calls.Add(1) }})
	defer w.Stop()
	st.paused.Store(true)
	w.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	st.paused.Store(false)
	w.SetPaused(false)
	time.Sleep(150 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("backstop resumed after the webhook arrived: %d", calls.Load())
	}
}

// Kodi paused with no pause webhook: one OnPause, then playing again calls OnResume; a pause webhook that comes in
// time means no OnPause
func TestBackstopPause(t *testing.T) {
	st := &kodiState{}
	st.playing.Store(true)
	srv := stateKodi(t, st)
	defer srv.Close()
	var paused, resumed atomic.Int32
	w := &Watcher{}
	w.StartWith(NewClient(srv.URL, "", ""), WatchOptions{Start: 0, Tracks: 2, Every: 20 * time.Millisecond, Confirm: 2,
		OnResume: func(int) { resumed.Add(1) }, OnStop: func() {}, OnPause: func() { paused.Add(1) }})
	defer w.Stop()
	time.Sleep(60 * time.Millisecond)
	st.paused.Store(true)
	time.Sleep(150 * time.Millisecond)
	if paused.Load() != 1 || resumed.Load() != 0 {
		t.Fatalf("Kodi paused: paused %d resumed %d", paused.Load(), resumed.Load())
	}
	st.paused.Store(false)
	time.Sleep(150 * time.Millisecond)
	if paused.Load() != 1 || resumed.Load() != 1 {
		t.Fatalf("Kodi playing again: paused %d resumed %d", paused.Load(), resumed.Load())
	}
	// Plex's pause webhook arrives first: the watch is paused already, no OnPause
	w.SetPaused(true)
	st.paused.Store(true)
	time.Sleep(150 * time.Millisecond)
	if paused.Load() != 1 {
		t.Fatalf("pause webhook came: paused %d", paused.Load())
	}
}
