package beqflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	l "log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/database"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/homeassistant"
	"github.com/iloveicedgreentea/go-plex/internal/plex"
	"github.com/iloveicedgreentea/go-plex/models"
)

// End to end: Plex metadata + Kodi playing track + ezBEQ catalogue -> what is loaded, held, notified.

var testStore *beqstore.Store

func TestMain(m *testing.M) {
	db, err := database.GetDB(":memory:")
	if err != nil {
		l.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err := database.RunMigrations(db); err != nil {
		l.Fatal(err)
	}
	if err := config.InitConfig(db); err != nil {
		l.Fatal(err)
	}
	if testStore, err = beqstore.Init(db); err != nil {
		l.Fatal(err)
	}
	code := m.Run()
	_ = db.Close()
	os.Exit(code)
}

// ---- fakes ----

type fakeEz struct {
	srv     *httptest.Server
	mu      sync.Mutex
	entries []beq.Entry
	last    string // entry loaded
	gains   []float64
	patches int
	deletes int
}

func newFakeEz(t *testing.T, entries []beq.Entry) *fakeEz {
	f := &fakeEz{entries: entries, last: "Empty"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/2/devices":
			slot := models.BeqSlots{ID: "1", Last: f.last, Active: true, Author: "", Gains: []models.BeqSlotValue{{ID: "1"}, {ID: "2"}}}
			for _, e := range f.entries {
				if e.ID == f.last {
					slot.Author = e.Author
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]models.BeqDevices{"master": {Name: "master", Slots: []models.BeqSlots{slot}}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/1/search":
			q := r.URL.Query()
			out := []beq.Entry{}
			for _, e := range f.entries {
				if id := q.Get("tmdbid"); id != "" && e.TMDB != id {
					continue
				}
				if txt := q.Get("text"); txt != "" && !strings.Contains(strings.ToLower(e.Title), strings.ToLower(txt)) {
					continue
				}
				if ct := q.Get("contenttypes"); ct != "" && !strings.EqualFold(e.ContentType, ct) {
					continue
				}
				out = append(out, e)
			}
			_ = json.NewEncoder(w).Encode(out)
		case r.Method == http.MethodPatch:
			var p models.BeqPatchV2
			_ = json.NewDecoder(r.Body).Decode(&p)
			f.patches++
			f.last, f.gains = p.Slots[0].Entry, p.Slots[0].Gains
			_, _ = w.Write([]byte("{}"))
		case r.Method == http.MethodDelete:
			f.deletes++
			f.last = "Empty"
			_, _ = w.Write([]byte("{}"))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeEz) client(t *testing.T) *ezbeq.BeqClient {
	u, _ := url.Parse(f.srv.URL)
	hc := retryablehttp.NewClient()
	hc.RetryMax = 0
	hc.Logger = nil
	c := &ezbeq.BeqClient{Scheme: u.Scheme, ServerURL: u.Hostname(), Port: u.Port(), HTTPClient: hc}
	if err := c.GetStatus(); err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fakeEz) state() (string, []float64, int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last, f.gains, f.patches, f.deletes
}

// Plex: one movie per rating key, as XML
type plexItem struct {
	key, title, file, edition, tmdb, res string
	tracks                               []string // <Stream .../> attribute strings, in order
}

func newFakePlex(t *testing.T, items ...plexItem) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, it := range items {
			if r.URL.Path == "/library/metadata/"+it.key {
				streams := ""
				for _, s := range it.tracks {
					streams += `<Stream streamType="2" ` + s + `/>`
				}
				guid := ""
				if it.tmdb != "" {
					guid = `<Guid id="tmdb://` + it.tmdb + `"/>`
				}
				fmt.Fprintf(w, `<MediaContainer><Video ratingKey="%s" key="/library/metadata/%s" title="%s" editionTitle="%s" type="movie">
<Media videoResolution="%s"><Part file="%s">%s</Part></Media>%s</Video></MediaContainer>`,
					it.key, it.key, it.title, it.edition, it.res, it.file, streams, guid)
				return
			}
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fakePlexClient(t *testing.T, srv *httptest.Server) *plex.PlexClient {
	u, _ := url.Parse(srv.URL)
	pc, _ := plex.NewClient(u.Scheme, u.Hostname(), u.Port())
	pc.HTTPClient.RetryMax = 0
	pc.HTTPClient.Logger = nil
	return pc
}

type fakeKodi struct {
	srv     *httptest.Server
	current atomic.Int32
	streams int
}

func newFakeKodi(t *testing.T, current, streams int) *fakeKodi {
	k := &fakeKodi{streams: streams}
	k.current.Store(int32(current))
	k.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var res any
		switch req.Method {
		case "Player.GetActivePlayers":
			res = []map[string]any{{"playerid": 1, "type": "video"}}
		case "Player.GetProperties":
			ss := []map[string]any{}
			for i := 0; i < k.streams; i++ {
				ss = append(ss, map[string]any{"index": i, "codec": "x", "channels": 2})
			}
			res = map[string]any{"currentaudiostream": ss[k.current.Load()], "audiostreams": ss}
		default:
			res = map[string]any{"item": map[string]any{"file": "x"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": res})
	}))
	t.Cleanup(k.srv.Close)
	return k
}

type fakeHA struct {
	srv  *httptest.Server
	mu   sync.Mutex
	msgs []string
}

func newFakeHA(t *testing.T) *fakeHA {
	h := &fakeHA{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.msgs = append(h.msgs, string(b))
		h.mu.Unlock()
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHA) client() *homeassistant.HomeAssistantClient {
	u, _ := url.Parse(h.srv.URL)
	return &homeassistant.HomeAssistantClient{ServerURL: u.Hostname(), Port: u.Port(), Scheme: u.Scheme}
}

func (h *fakeHA) messages() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.msgs...)
}

func saveConfig(t *testing.T, ez *fakeEz, ha *fakeHA, kodiURL string, mutate func(*models.EZBEQConfig)) {
	t.Helper()
	u, _ := url.Parse(ez.srv.URL)
	c := models.EZBEQConfig{
		Enabled: true, NotifyOnLoad: true, Slots: []int{1}, URL: u.Hostname(), Port: u.Port(), Scheme: u.Scheme,
		PreferredAuthor: "aron7awol, t1g8rsfan, mobe1969", HoldAICreated: true, AutoApproveThreadCuts: true,
		ExactCodecDetection: true, KodiTrackLookup: true, KodiFollowSwitches: true, KodiURL: kodiURL,
	}
	if mutate != nil {
		mutate(&c)
	}
	if err := config.GetConfig().SaveConfig(&c); err != nil {
		t.Fatal(err)
	}
	hu, _ := url.Parse(ha.srv.URL)
	if err := config.GetConfig().SaveConfig(&models.HomeAssistantConfig{Enabled: true, NotifyEndpointName: "notify.kodi",
		URL: hu.Hostname(), Port: hu.Port(), Scheme: hu.Scheme}); err != nil {
		t.Fatal(err)
	}
}

const (
	stereo = `codec="ac3" channels="2" audioChannelLayout="stereo" languageCode="eng" displayTitle="English (AC3 Stereo)"`
	atmos  = `codec="truehd" profile="dolby truehd + dolby atmos" channels="8" audioChannelLayout="7.1" languageCode="eng" default="1" selected="1" displayTitle="English (TRUEHD 7.1 + Atmos)"`
	dtsx   = `codec="dca" profile="ma + dts:x" channels="8" audioChannelLayout="7.1" languageCode="eng" displayTitle="English (DCA 7.1)"`
)

func play(t *testing.T, pc *plex.PlexClient, ez *fakeEz, ha *fakeHA, key, tmdb string, year int) error {
	t.Helper()
	bc := ez.client(t)
	ev := &models.Event{Action: models.ActionPlay, Metadata: models.Metadata{Key: "/library/metadata/" + key, TMDB: tmdb, Year: year, Type: models.MediaTypeMovie}}
	req := bc.NewRequest(context.Background(), false, year, models.MediaTypeMovie, models.EditionNone, tmdb, "")
	return Play(context.Background(), ev, pc, bc, ha.client(), req)
}

// Wakanda Forever: track 1 stereo, track 2 Atmos. Kodi says track 2 is playing: the Atmos BEQ loads at 0 dB.
// Then the user switches to stereo in Kodi: the BEQ is unloaded; back to Atmos: loaded again.
func TestPlayUsesKodiTrackAndFollowsSwitches(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "aron", Title: "Black Panther: Wakanda Forever", Year: 2022, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "505642", Digest: "a", MV: 2},
		{ID: "mobe", Title: "Black Panther: Wakanda Forever", Year: 2022, Author: "mobe1969", AudioTypes: []string{"Atmos", "DD+ Atmos"}, TMDB: "505642", Digest: "b"},
	})
	k := newFakeKodi(t, 1, 2)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, nil)
	px := newFakePlex(t, plexItem{key: "12339", title: "Black Panther: Wakanda Forever", tmdb: "505642", res: "4k",
		file: "/Tower/Movies/Black Panther Wakanda Forever (2022) Remux 2160p HDR AC3 2.0.mkv", tracks: []string{stereo, atmos}})
	pc := fakePlexClient(t, px)
	defer StopWatching()

	if err := play(t, pc, ez, ha, "12339", "505642", 2022); err != nil {
		t.Fatal(err)
	}
	last, gains, _, _ := ez.state()
	if last != "aron" || gains[0] != 0 {
		t.Fatalf("loaded %s at %v, want aron at 0 dB (MV never applied)", last, gains)
	}
	if m := ha.messages(); len(m) != 1 || !strings.Contains(m[0], "BEQ loaded") {
		t.Fatalf("notifications %v", m)
	}

	// switch to stereo: needs two polls (5 s each) in the real thing; drive the callback directly
	k.current.Store(0)
	onTrackSwitch(0)
	if last, _, _, _ = ez.state(); last != "Empty" {
		t.Fatalf("after switch to stereo: %s loaded", last)
	}
	onTrackSwitch(1)
	if last, _, _, _ = ez.state(); last != "aron" {
		t.Fatalf("after switch back: %s", last)
	}
	m := ha.messages()
	if len(m) != 3 || !strings.Contains(m[1], "unloaded") {
		t.Fatalf("notifications %v", m)
	}
}

// Kodi not answering: Plex's stored track is used
func TestPlayFallsBackToPlexTrack(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "jp", Title: "Jurassic Park", Year: 1993, Author: "aron7awol", AudioTypes: []string{"DTS:X"}, TMDB: "329", Digest: "a"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "127.0.0.1:1", nil) // nothing listens there
	px := newFakePlex(t, plexItem{key: "5", title: "Jurassic Park", tmdb: "329", res: "4k", file: "/m/Jurassic Park (1993).mkv",
		tracks: []string{dtsx + ` selected="1"`}})
	if err := play(t, fakePlexClient(t, px), ez, ha, "5", "329", 1993); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "jp" {
		t.Fatalf("DTS:X BEQ not loaded: %s", last)
	}
	raw, _ := testStore.Match("plex:5")
	var v MatchView
	_ = json.Unmarshal(raw, &v)
	if !strings.HasPrefix(v.Subject.TrackFrom, "plex (kodi") || v.Subject.File.Codec != "DTS:X" {
		t.Fatalf("track source %q codec %q", v.Subject.TrackFrom, v.Subject.File.Codec)
	}
}

// An AI-made BEQ is held: nothing loads, the queue gets it, and every play notifies
func TestHeldBEQNotifiesEveryPlayAndApprovalLoads(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "cww", Title: "Charlie Wilson's War", Year: 2007, Author: "remixmark", Edition: "UHD", Note: "AI Created", AudioTypes: []string{"DTS-HD MA 5.1"}, TMDB: "6538", Digest: "d1"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.KodiTrackLookup = false })
	px := newFakePlex(t, plexItem{key: "77", title: "Charlie Wilson's War", tmdb: "6538", res: "4k", file: "/m/cww.mkv",
		tracks: []string{`codec="dca" profile="ma" channels="6" audioChannelLayout="5.1(side)" languageCode="eng"`}})
	pc := fakePlexClient(t, px)
	for i := 0; i < 2; i++ {
		if err := play(t, pc, ez, ha, "77", "6538", 2007); err != nil {
			t.Fatal(err)
		}
	}
	if last, _, patches, _ := ez.state(); last != "Empty" || patches != 0 {
		t.Fatalf("held BEQ was loaded: %s", last)
	}
	if m := ha.messages(); len(m) != 2 || !strings.Contains(m[0], "held for review") {
		t.Fatalf("want a held notification per play: %v", m)
	}
	q, _ := testStore.Queue("pending")
	found := false
	for _, it := range q {
		if it.EntryID == "cww" && it.Kind == string(beq.HoldAI) {
			found = true
		}
	}
	if !found {
		t.Fatalf("not queued: %+v", q)
	}
	_ = testStore.Decide(beq.Entry{ID: "cww", Digest: "d1"}, true, "")
	if err := play(t, pc, ez, ha, "77", "6538", 2007); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "cww" {
		t.Fatalf("approved BEQ not loaded: %s", last)
	}
}

// The original codec logic stays available behind the toggle
func TestExactDetectionOffUsesOriginalLogic(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "jp", Title: "Jurassic Park", Year: 1993, Author: "aron7awol", AudioTypes: []string{"DTS:X"}, TMDB: "329", Digest: "a"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.ExactCodecDetection = false; c.KodiTrackLookup = false })
	px := newFakePlex(t, plexItem{key: "6", title: "Jurassic Park", tmdb: "329", res: "4k", file: "/m/jp.mkv", tracks: []string{dtsx}})
	_ = play(t, fakePlexClient(t, px), ez, ha, "6", "329", 1993)
	// the original logic can't see DTS:X in "DCA 7.1": nothing loads, as today
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("original logic loaded %s", last)
	}
}

func TestDescribeEpisodeAndClip(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "groot", Title: "I Am Groot", Year: 2022, Author: "aron7awol", AudioTypes: []string{"DD+ Atmos"}, ContentType: "TV", Season: "1", Digest: "g"},
		{ID: "ironman", Title: "Iron Man", Year: 2008, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "1726", Digest: "i"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.KodiTrackLookup = false })
	ddpAtmos := `codec="eac3" profile="dolby digital plus + dolby atmos" channels="6" audioChannelLayout="5.1(side)" languageCode="eng"`
	px := newFakePlex(t,
		plexItem{key: "101", title: "Groot's First Steps", res: "4k", file: "/m/I.Am.Groot.101.Groot's.First.Steps.WEB-DL.2160p.mkv", tracks: []string{ddpAtmos}},
		plexItem{key: "102", title: "Iron Man Post Credits Scene", res: "4k", file: "/m/Iron Man Post Credits Scene (2008).mkv", tracks: []string{atmos}},
	)
	pc := fakePlexClient(t, px)
	if err := play(t, pc, ez, ha, "101", "", 2022); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "groot" {
		t.Fatalf("episode: %s", last)
	}
	if err := play(t, pc, ez, ha, "102", "", 2008); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "ironman" {
		t.Fatalf("clip: %s", last)
	}
	_ = time.Second
}
