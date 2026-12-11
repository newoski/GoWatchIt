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
	w.Start(NewClient(srv.URL, "", ""), 1, 20*time.Millisecond, 2, func(i int) {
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
