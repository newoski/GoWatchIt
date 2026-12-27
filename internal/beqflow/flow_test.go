package beqflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	l "log"
	"log/slog"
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
	srv      *httptest.Server
	mu       sync.Mutex
	entries  []beq.Entry
	last     string // entry loaded
	gains    []float64
	patches  int
	deletes  int
	searches int
}

func newFakeEz(t *testing.T, entries []beq.Entry) *fakeEz {
	f := &fakeEz{entries: entries, last: "Empty"}
	forgetSearches() // each test's catalogue is its own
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
			f.searches++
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
	typ, show, season, episode           string   // TV library episodes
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
				typ := it.typ
				if typ == "" {
					typ = "movie"
				}
				fmt.Fprintf(w, `<MediaContainer><Video ratingKey="%s" key="/library/metadata/%s" title="%s" editionTitle="%s" type="%s" grandparentTitle="%s" parentIndex="%s" index="%s" year="1999">
<Media videoResolution="%s"><Part file="%s">%s</Part></Media>%s</Video></MediaContainer>`,
					it.key, it.key, it.title, it.edition, typ, it.show, it.season, it.episode, it.res, it.file, streams, guid)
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
	idle    atomic.Bool // nothing playing yet
	asked   atomic.Int32
	file    atomic.Value // what Player.GetItem reports (default "x")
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
			k.asked.Add(1)
			if k.idle.Load() {
				res = []any{}
			} else {
				res = []map[string]any{{"playerid": 1, "type": "video"}}
			}
		case "Player.GetProperties":
			ss := []map[string]any{}
			for i := 0; i < k.streams; i++ {
				ss = append(ss, map[string]any{"index": i, "codec": "x", "channels": 2})
			}
			res = map[string]any{"currentaudiostream": ss[k.current.Load()], "audiostreams": ss}
		default:
			f, _ := k.file.Load().(string)
			if f == "" {
				f = "x"
			}
			res = map[string]any{"item": map[string]any{"file": f}}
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
		Enabled: true, NotifyOnLoad: true, NotifyOnUnLoad: true, Slots: []int{1}, URL: u.Hostname(), Port: u.Port(), Scheme: u.Scheme,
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
	if err := config.GetConfig().SaveConfig(&models.HomeAssistantConfig{
		Enabled: true, NotifyEndpointName: "notify.kodi",
		URL: hu.Hostname(), Port: hu.Port(), Scheme: hu.Scheme,
	}); err != nil {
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
	px := newFakePlex(t, plexItem{
		key: "12339", title: "Black Panther: Wakanda Forever", tmdb: "505642", res: "4k",
		file: "/Tower/Movies/Black Panther Wakanda Forever (2022) Remux 2160p HDR AC3 2.0.mkv", tracks: []string{stereo, atmos},
	})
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
	px := newFakePlex(t, plexItem{
		key: "5", title: "Jurassic Park", tmdb: "329", res: "4k", file: "/m/Jurassic Park (1993).mkv",
		tracks: []string{dtsx + ` selected="1"`},
	})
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
	_ = testStore.Undecide("cww", "") // the store is shared across runs (-count)
	ez := newFakeEz(t, []beq.Entry{
		{ID: "cww", Title: "Charlie Wilson's War", Year: 2007, Author: "remixmark", Edition: "UHD", Note: "AI Created", AudioTypes: []string{"DTS-HD MA 5.1"}, TMDB: "6538", Digest: "d1"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.KodiTrackLookup = false })
	px := newFakePlex(t, plexItem{
		key: "77", title: "Charlie Wilson's War", tmdb: "6538", res: "4k", file: "/m/cww.mkv",
		tracks: []string{`codec="dca" profile="ma" channels="6" audioChannelLayout="5.1(side)" languageCode="eng"`},
	})
	pc := fakePlexClient(t, px)
	for i := 0; i < 2; i++ {
		if err := play(t, pc, ez, ha, "77", "6538", 2007); err != nil {
			t.Fatal(err)
		}
	}
	if last, _, patches, _ := ez.state(); last != "Empty" || patches != 0 {
		t.Fatalf("held BEQ was loaded: %s", last)
	}
	if m := ha.messages(); len(m) != 2 || !strings.Contains(m[0], "BEQ Held for Review") {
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

func TestSameFile(t *testing.T) {
	plexFile := `/media/Movies/Wakanda Forever (2022)/Black Panther Wakanda Forever (2022) Remux 2160p.mkv`
	cases := []struct {
		kodi string
		want bool
	}{
		{"", true},
		{"x", true},
		{"plugin://plugin.video.plexkodiconnect/movies/?plex_id=42&plex_type=movie&mode=play", true},
		{"plugin://plugin.video.plexkodiconnect/movies/?plex_id=43&plex_type=movie&mode=play", false},
		{"smb://TOWER/Movies/Wakanda%20Forever%20(2022)/Black%20Panther%20Wakanda%20Forever%20(2022)%20Remux%202160p.mkv", true},
		{"smb://TOWER/Movies/Iron Man (2008)/Iron Man (2008).mkv", false},
		{"http://192.168.50.233:32400/library/parts/99/1700000000/file.mkv?X-Plex-Token=abc", true},
		{"nfs://tower/mnt/user/Movies/Black Panther Wakanda Forever (2022) Remux 2160p.MKV", true},
	}
	for _, c := range cases {
		if got := sameFile(c.kodi, "42", plexFile); got != c.want {
			t.Errorf("%q: %v", c.kodi, got)
		}
	}
}

func TestClassify(t *testing.T) {
	mk := func(typ, title, gp, pi, idx, file string) *models.MediaContainer {
		mc := &models.MediaContainer{}
		mc.Video.Type, mc.Video.Title, mc.Video.GrandparentTitle = typ, title, gp
		mc.Video.ParentIndex, mc.Video.Index = pi, idx
		mc.Video.Media.Part.File = file
		return mc
	}
	log := slog.Default()
	cases := []struct {
		name   string
		mc     *models.MediaContainer
		cfg    models.EZBEQConfig
		kind   string
		parent string
		se, ep int
	}{
		{"plex tv library", mk("episode", "Echoes", "Hawkeye (2021)", "1", "3", "/tv/Hawkeye/Season 01/Hawkeye - S01E03.mkv"), models.EZBEQConfig{}, KindEpisode, "Hawkeye", 1, 3},
		{"disney file in movies", mk("movie", "Seekest Thou the Road", "", "", "", "/m/Agatha.All.Along.101.Seekest.Thou.The.Road.WEB-DL.mkv"), models.EZBEQConfig{}, KindEpisode, "Agatha All Along", 1, 1},
		{"SxxEyy file in movies", mk("movie", "Pilot", "", "", "", "/m/Some Show - S02E10 - Pilot.mkv"), models.EZBEQConfig{}, KindEpisode, "Some Show", 2, 10},
		{"movie", mk("movie", "Blade Runner 2049", "", "", "", "/m/Blade.Runner.2049.2017.2160p.mkv"), models.EZBEQConfig{}, KindMovie, "", 0, 0},
		{"movie with spaces", mk("movie", "U-571", "", "", "", "/m/U-571 (2000) Remux 2160p.mkv"), models.EZBEQConfig{}, KindMovie, "", 0, 0},
		{"clip", mk("movie", "Thor Ragnorak Post Credits Scene #2", "", "", "", "/m/Thor Ragnorak Post-Credits Scene #2 (2017).mkv"), models.EZBEQConfig{}, KindClip, "Thor Ragnorak", 0, 0},
		{"tv folder, no numbers in the name", mk("movie", "Glorious Purpose", "", "", "", `\\TOWER\Media\TV\Loki (2021)\Season 01\Loki - Glorious Purpose.mkv`), models.EZBEQConfig{MediaFolders: "/media/tv = tv"}, KindEpisode, "Loki", 0, 0},
		{"tv folder, S01E01", mk("movie", "Glorious Purpose", "", "", "", "/media/TV/Loki/Loki - S01E01 - Glorious Purpose.mkv"), models.EZBEQConfig{MediaFolders: "/media/tv = tv"}, KindEpisode, "Loki", 1, 1},
		{"movies folder: no episode guessing", mk("movie", "Room 237", "", "", "", "/media/Movies/Room.237.2012.mkv"), models.EZBEQConfig{MediaFolders: "/media/movies = movies"}, KindMovie, "", 0, 0},
		{"movies folder: clips still found", mk("movie", "Iron Man Post Credits Scene", "", "", "", "/media/Movies/Iron Man Post Credits Scene (2008).mkv"), models.EZBEQConfig{MediaFolders: "/media/movies = movies"}, KindClip, "Iron Man", 0, 0},
		{"both folder (Owen's MCU folder)", mk("movie", "The Goldfish Problem", "", "", "", "/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)/Disney+/Moon Knight/Moon.Knight.101.The.Goldfish.Problem.mkv"), models.EZBEQConfig{MediaFolders: "/movies/Marvel Cinematic Universe Collection (The Multiverse Saga) = both; /movies = movies"}, KindEpisode, "Moon Knight", 1, 1},
		{"both folder, a movie", mk("movie", "Iron Man", "", "", "", "/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)/Iron Man (2008)/Iron Man (2008).mkv"), models.EZBEQConfig{MediaFolders: "/movies/Marvel Cinematic Universe Collection (The Multiverse Saga) = both"}, KindMovie, "", 0, 0},
		{"custom episode pattern", mk("movie", "x", "", "", "", "/m/Show_Name_s3e7.mkv"), models.EZBEQConfig{EpisodeFilePatterns: `(?i)^(?P<show>.+?)_s(?P<season>\d+)e(?P<episode>\d+)`}, KindEpisode, "Show Name", 3, 7},
		{"custom clip pattern", mk("movie", "Iron Man - Stinger", "", "", "", "/m/a.mkv"), models.EZBEQConfig{ClipTitlePatterns: `\s*-\s*Stinger$`}, KindClip, "Iron Man", 0, 0},
		{"bad pattern falls back", mk("movie", "x", "", "", "", "/m/Agatha.All.Along.102.X.mkv"), models.EZBEQConfig{EpisodeFilePatterns: `(`}, KindEpisode, "Agatha All Along", 1, 2},
	}
	for _, c := range cases {
		s := Subject{Kind: KindMovie, Title: c.mc.Video.Title}
		classify(&s, c.mc, c.cfg, log)
		if s.Kind != c.kind || s.Parent != c.parent || s.File.Season != c.se || s.File.Episode != c.ep {
			t.Errorf("%s: %s %q %d %d", c.name, s.Kind, s.Parent, s.File.Season, s.File.Episode)
		}
	}
}

func TestSkipped(t *testing.T) {
	mc := &models.MediaContainer{}
	mc.Video.Type = "episode"
	if skip, _ := skipped(Subject{Kind: KindEpisode}, mc, models.EZBEQConfig{EnableTVBEQ: false}); !skip {
		t.Fatal("TV off not honoured")
	}
	mc.Video.Type = "movie"
	if skip, _ := skipped(Subject{Kind: KindEpisode}, mc, models.EZBEQConfig{EnableTVBEQ: false}); skip {
		t.Fatal("episode file in a movie library follows the movies")
	}
}

// An episode from a Plex TV library: show, season and episode come from Plex, the TV switch applies
func TestPlayTVLibraryEpisode(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "hk1", Title: "Hawkeye", Year: 2021, Author: "aron7awol", AudioTypes: []string{"Atmos"}, ContentType: "TV", Season: "1", Episodes: "1-2", Digest: "a"},
		{ID: "hk2", Title: "Hawkeye", Year: 2021, Author: "aron7awol", AudioTypes: []string{"Atmos"}, ContentType: "TV", Season: "1", Episodes: "3-6", Digest: "b"},
		{ID: "movie", Title: "Hawkeye", Year: 2021, Author: "aron7awol", AudioTypes: []string{"Atmos"}, Digest: "c"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.KodiTrackLookup = false; c.EnableTVBEQ = true })
	px := newFakePlex(t, plexItem{
		key: "301", title: "Echoes", res: "4k", typ: "episode", show: "Hawkeye (2021)", season: "1", episode: "3",
		file: "/tv/Hawkeye (2021)/Season 01/Hawkeye (2021) - S01E03 - Echoes.mkv", tracks: []string{atmos},
	})
	pc := fakePlexClient(t, px)
	if err := play(t, pc, ez, ha, "301", "", 2021); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "hk2" {
		t.Fatalf("episode 3 loaded %s", last)
	}
	// TV switched off: unloads, loads nothing
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.KodiTrackLookup = false; c.EnableTVBEQ = false })
	if err := play(t, pc, ez, ha, "301", "", 2021); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("TV off loaded %s", last)
	}
}

// Kodi's player isn't up when the play event arrives: Plex's stored track is used (stereo here, so nothing
// loads) and the watch picks up the Atmos track once Kodi reports it
func TestKodiNotPlayingYet(t *testing.T) {
	retryWait = 10 * time.Millisecond
	defer func() { retryWait = time.Second }()
	ez := newFakeEz(t, []beq.Entry{{ID: "aron", Title: "W", Year: 2022, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "505642", Digest: "a"}})
	k := newFakeKodi(t, 1, 2)
	k.idle.Store(true)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiPollSeconds = 1; c.KodiConfirmPolls = 1 })
	stereoSel := strings.Replace(stereo, `displayTitle`, `selected="1" displayTitle`, 1)
	atmosPlain := strings.Replace(strings.Replace(atmos, ` default="1"`, "", 1), ` selected="1"`, "", 1)
	px := newFakePlex(t, plexItem{key: "1", title: "W", tmdb: "505642", res: "4k", file: "/m/W (2022).mkv", tracks: []string{stereoSel, atmosPlain}})
	defer StopWatching()
	if err := play(t, fakePlexClient(t, px), ez, ha, "1", "505642", 2022); err != nil {
		t.Fatal(err)
	}
	if k.asked.Load() != 3 {
		t.Fatalf("Kodi asked %d times, want 3 tries", k.asked.Load())
	}
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("stereo (Plex's track) loaded %s", last)
	}
	k.idle.Store(false) // Kodi starts playing, on the Atmos track
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if last, _, _, _ := ez.state(); last == "aron" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the watch never loaded the Atmos BEQ")
}

// ezBEQ's text search is "title contains the text": names whose punctuation differs from the catalogue's must
// still be found (catalogue titles below are real)
func TestNameSearch(t *testing.T) {
	catalogue := []beq.Entry{
		{ID: "dd", Title: "Daredevil: Born Again", ContentType: "TV"},
		{ID: "sh", Title: "She-Hulk: Attorney at Law", ContentType: "TV"},
		{ID: "aw", Title: "Ant-Man and the Wasp", Year: 2018},
		{ID: "sm", Title: "Spider-Man: Homecoming", Year: 2017},
		{ID: "g2", Title: "Guardians of the Galaxy Vol. 2", Year: 2017},
		{ID: "dw", Title: "Deadpool & Wolverine", Year: 2024},
		{ID: "xo", Title: "X-Men Origins: Wolverine", Year: 2009},
		{ID: "am", Title: "Ant-Man", Year: 2015},
	}
	like := func(text string) []beq.Entry {
		out := []beq.Entry{}
		for _, e := range catalogue {
			if strings.Contains(strings.ToLower(e.Title), strings.ToLower(text)) {
				out = append(out, e)
			}
		}
		return out
	}
	for name, want := range map[string]string{"Daredevil Born Again": "dd", "She-Hulk- Attorney at Law": "sh"} {
		got := EpisodeEntries(like(searchWord(name)), name)
		if len(got) != 1 || got[0].ID != want {
			t.Errorf("show %q: %+v", name, got)
		}
	}
	for name, want := range map[string]string{
		"Ant Man and the Wasp": "aw", "Spider Man Homecoming": "sm",
		"Guardians of the Galaxy Vol 2": "g2", "Deadpool and Wolverine": "dw", "X Men Origins Wolverine": "xo", "Ant Man": "am",
	} {
		got := ClipEntries(like(searchWord(name)), name, 0)
		if len(got) != 1 || got[0].ID != want {
			t.Errorf("film %q: %+v", name, got)
		}
	}
	if w := searchWord(`Groot's "First" Steps`); strings.ContainsAny(w, `"'`) {
		t.Errorf("quotes sent to ezBEQ: %q", w)
	}
}

// a scan/recheck takes the year from Plex when the file name has none, and records the match
func TestCheckOneUsesPlexYear(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{{ID: "x", Title: "X", Year: 1999, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "1", Digest: "d"}})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", nil)
	px := newFakePlex(t, plexItem{key: "55", title: "X", tmdb: "1", res: "4k", file: "/m/X.mkv", tracks: []string{atmos}})
	v, err := checkOne(context.Background(), fakePlexClient(t, px), ez.client(t), testStore, config.GetEZBeqConfig(), "55", "scan")
	if err != nil {
		t.Fatal(err)
	}
	if v.Subject.Year != 1999 || v.Status != beq.StatusLoads || v.Subject.Path != "/m/X.mkv" {
		t.Fatalf("%d %s %q", v.Subject.Year, v.Status, v.Subject.Path)
	}
	if m, _ := testStore.Match("plex:55"); m == nil {
		t.Fatal("match not recorded")
	}
}

// Plex sent no resume after a pause, then no stop (Owen's Apocalypse Now run): the Kodi backstop reloads on Kodi's
// track when Kodi plays again, and unloads when Kodi stops; with the backstop off, a pause ends the watch as before
func TestKodiBackstopResumeAndStop(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "aron", Title: "Black Panther: Wakanda Forever", Year: 2022, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "505642", Digest: "a"},
	})
	k := newFakeKodi(t, 1, 2)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiBackstop, c.KodiFastStart = true, true })
	px := newFakePlex(t, plexItem{
		key: "12339", title: "Black Panther: Wakanda Forever", tmdb: "505642", res: "4k",
		file: "/Tower/Movies/Black Panther Wakanda Forever (2022) Remux 2160p HDR AC3 2.0.mkv", tracks: []string{stereo, atmos},
	})
	pc := fakePlexClient(t, px)
	defer StopWatching()
	if err := play(t, pc, ez, ha, "12339", "505642", 2022); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("after play: %s", last)
	}
	// pause webhook: unloaded, and the watch carries on (paused)
	Paused()
	bc := ez.client(t)
	if err := bc.UnloadBeqProfile(bc.NewRequest(context.Background(), false, 2022, models.MediaTypeMovie, models.EditionNone, "505642", "")); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("after pause: %s", last)
	}
	// Kodi plays again on the Atmos track, no resume webhook: the backstop reloads (driven directly, as the
	// watcher's polls are tested in the kodi package)
	onKodiResume(1)
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("after Kodi resumed: %s", last)
	}
	// Kodi paused, no pause webhook: unloaded and notified; a stale watch's pause does nothing; playing again reloads
	onKodiPause(&playState{})
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("a stale watch's pause unloaded the playing title: %s", last)
	}
	onKodiPause(nil)
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("after Kodi paused: %s", last)
	}
	if m := ha.messages(); !strings.Contains(m[len(m)-1], "Kodi paused") {
		t.Fatalf("notifications %v", m)
	}
	onKodiResume(1)
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("after Kodi resumed from its own pause: %s", last)
	}
	st := beqstore.Get()
	row, _ := st.Match("plex:12339")
	if !strings.Contains(string(row), `"source":"kodi resume"`) {
		t.Fatalf("resume not recorded as a Kodi resume")
	}
	// Kodi stops, no stop webhook: unloaded, notified, and nothing left to act on
	// a stop backstop from an older watch while this title plays: nothing happens
	onKodiStop(&playState{})
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("a stale watch's stop unloaded the playing title: %s", last)
	}
	reapply(&playState{}, 0, false)
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("a stale watch's switch changed the playing title: %s", last)
	}
	onKodiStop(nil)
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("after Kodi stopped: %s", last)
	}
	if m := ha.messages(); !strings.Contains(m[len(m)-1], "Kodi stopped") {
		t.Fatalf("notifications %v", m)
	}
	onKodiResume(1) // a late callback after the stop: nothing playing any more, nothing loads
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("late resume after stop loaded %s", last)
	}
}

// season 0 specials: Plex's season 0 and an S00Exx file name mark a special; a missing season does not
func TestClassifySpecials(t *testing.T) {
	mk := func(typ, title, gp, pi, idx, file string) *models.MediaContainer {
		mc := &models.MediaContainer{}
		mc.Video.Type, mc.Video.Title, mc.Video.GrandparentTitle = typ, title, gp
		mc.Video.ParentIndex, mc.Video.Index = pi, idx
		mc.Video.Media.Part.File = file
		return mc
	}
	cases := []struct {
		name    string
		mc      *models.MediaContainer
		cfg     models.EZBEQConfig
		special bool
		se, ep  int
	}{
		{"plex tv library S00E03", mk("episode", "Episode 3", "Band of Brothers", "0", "3", "/tv/Band of Brothers/Specials/Band.of.Brothers.S00E03.We.Stand.Alone.Together.mkv"), models.EZBEQConfig{}, true, 0, 3},
		{"plex tv library S01E03", mk("episode", "Episode 3", "Band of Brothers", "1", "3", "/tv/Band of Brothers/Season 1/Band.of.Brothers.S01E03.Carentan.mkv"), models.EZBEQConfig{}, false, 1, 3},
		{"plex tv library, no season", mk("episode", "Pilot", "Some Show", "", "1", "/tv/Some Show/x.mkv"), models.EZBEQConfig{}, false, 0, 1},
		{"tv folder S00E99 name", mk("movie", "He Has Seen War", "", "", "", "/media/TV/The Pacific/The.Pacific.S00E99.He.Has.Seen.War.mkv"), models.EZBEQConfig{MediaFolders: "/media/tv = tv"}, true, 0, 99},
		{"mixed folder S00E02 name", mk("movie", "Behind the Scenes", "", "", "", "/m/Band.of.Brothers.S00E02.Behind.the.Scenes.mkv"), models.EZBEQConfig{}, true, 0, 2},
		{"tv folder, no numbers", mk("movie", "Glorious Purpose", "", "", "", "/media/TV/Loki/Loki - Glorious Purpose.mkv"), models.EZBEQConfig{MediaFolders: "/media/tv = tv"}, false, 0, 0},
	}
	for _, c := range cases {
		s := Subject{Title: c.mc.Video.Title}
		classify(&s, c.mc, c.cfg, slog.Default())
		if s.Kind != KindEpisode || s.File.Special != c.special || s.File.Season != c.se || s.File.Episode != c.ep {
			t.Errorf("%s: kind %s special %v S%dE%d", c.name, s.Kind, s.File.Special, s.File.Season, s.File.Episode)
		}
	}
}

// the safety net follows "Use Kodi Playback Signals"
func TestSafetyNetFollowsKodiSignals(t *testing.T) {
	if !safetyNet(models.EZBEQConfig{KodiFastStart: true, KodiBackstop: true}) {
		t.Fatal("on")
	}
	if safetyNet(models.EZBEQConfig{KodiFastStart: false, KodiBackstop: true}) {
		t.Fatal("Kodi signals off: no safety net")
	}
}

// El Mariachi on Owen's Tower (Dec 14): Plex picked the English AC3 2.0 dub (track 2); mobe1969's BEQ is for the
// Spanish DTS-HD MA 2.0 original (track 1). Nothing loads, and the Matches page and the notification say which
// track has one.
func TestOtherTrackHasBEQ(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "em", Title: "El Mariachi", Year: 1992, Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 2.0"}, Language: "Spanish", TMDB: "9367", Digest: "em1"},
	})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", func(c *models.EZBEQConfig) { c.KodiTrackLookup = false })
	px := newFakePlex(t, plexItem{
		key: "88", title: "El Mariachi", tmdb: "9367", res: "1080", file: "/m/El Mariachi (1993) Remux 1080p DTS-HD MA 2.0.mkv",
		tracks: []string{
			`codec="dca" profile="ma" channels="2" audioChannelLayout="stereo" languageCode="spa"`,
			`codec="ac3" channels="2" audioChannelLayout="stereo" languageCode="eng" selected="1"`,
		},
	})
	if err := play(t, fakePlexClient(t, px), ez, ha, "88", "9367", 1992); err != nil {
		t.Fatal(err)
	}
	if last, _, patches, _ := ez.state(); last == "em" || patches != 0 {
		t.Fatalf("loaded a BEQ for a track that isn't playing: %s", last)
	}
	raw, _ := testStore.Match("plex:88")
	var v MatchView
	_ = json.Unmarshal(raw, &v)
	want := "No BEQ for this track (DD 2.0). Track 1 (Spanish DTS-HD MA 2.0) has one: switch it in Plex"
	if v.Why != want || v.AltTrack != "track 1 (Spanish DTS-HD MA 2.0)" {
		t.Fatalf("why %q alt %q", v.Why, v.AltTrack)
	}
	if m := ha.messages(); len(m) != 1 || m[0] != `{"message":"BEQ available for track 1 (Spanish DTS-HD MA 2.0)","data":{"displaytime":15000}}` {
		t.Fatalf("notification: %v", m)
	}
}
