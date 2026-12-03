package ezbeq

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Tests for the BEQ MV rules, author priority/blacklist and resume path.
// They run against a fake ezBEQ server, so no hardware or network is needed.

// Catch Me If You Can (2002), remixmark, DTS-HD MA 5.1, MV +8 dB: the case that sounded horrible at full MV
const catchMeTMDB = "640"

type fakeEzbeq struct {
	srv      *httptest.Server
	mu       sync.Mutex
	catalog  []models.BeqCatalog
	searches []url.Values
	patches  map[string][]models.BeqPatchV2 // device -> payloads
	deletes  []string                       // request paths
}

func newFakeEzbeq(t *testing.T, catalog []models.BeqCatalog) *fakeEzbeq {
	t.Helper()
	f := &fakeEzbeq{catalog: catalog, patches: map[string][]models.BeqPatchV2{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/2/devices":
			_ = json.NewEncoder(w).Encode(map[string]models.BeqDevices{
				"master": {Name: "master", Slots: []models.BeqSlots{{ID: "1", Active: true, Last: "Empty"}}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/1/search":
			q := r.URL.Query()
			f.searches = append(f.searches, q)
			// mimic ezBEQ: filter on the query params, no ordering guarantees
			out := []models.BeqCatalog{}
			for _, e := range f.catalog {
				if q.Get("tmdbid") != "" && e.MovieDbID != q.Get("tmdbid") {
					continue
				}
				if authors := q["authors"]; len(authors) > 0 && !containsFold(authors, e.Author) {
					continue
				}
				if at := q.Get("audiotypes"); at != "" && !containsFold(e.AudioTypes, at) {
					continue
				}
				out = append(out, e)
			}
			_ = json.NewEncoder(w).Encode(out)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/2/devices/"):
			body, _ := io.ReadAll(r.Body)
			var p models.BeqPatchV2
			if err := json.Unmarshal(body, &p); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			dev := strings.TrimPrefix(r.URL.Path, "/api/2/devices/")
			f.patches[dev] = append(f.patches[dev], p)
			_, _ = w.Write([]byte("{}"))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/1/devices/"):
			f.deletes = append(f.deletes, r.URL.Path)
			_, _ = w.Write([]byte("{}"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// client points a BeqClient at the fake server (no retries, so failures are fast)
func (f *fakeEzbeq) client(t *testing.T) *BeqClient {
	t.Helper()
	u, err := url.Parse(f.srv.URL)
	require.NoError(t, err)
	hc := retryablehttp.NewClient()
	hc.RetryMax = 0
	hc.Logger = nil
	c := &BeqClient{Scheme: u.Scheme, ServerURL: u.Hostname(), Port: u.Port(), HTTPClient: hc}
	require.NoError(t, c.GetStatus())
	return c
}

func (f *fakeEzbeq) lastGains(t *testing.T, device string) []float64 {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.patches[device]
	require.NotEmpty(t, p, "no PATCH sent to %s", device)
	last := p[len(p)-1]
	require.NotEmpty(t, last.Slots)
	return last.Slots[0].Gains
}

func (f *fakeEzbeq) lastEntry(t *testing.T, device string) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.patches[device]
	require.NotEmpty(t, p, "no PATCH sent to %s", device)
	return p[len(p)-1].Slots[0].Entry
}

func (f *fakeEzbeq) patchCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, p := range f.patches {
		n += len(p)
	}
	return n
}

func (f *fakeEzbeq) searchCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.searches)
}

func entry(id, author string, mv float64, tmdb string, codecs ...string) models.BeqCatalog {
	return models.BeqCatalog{ID: id, Title: "Test " + tmdb, Year: 2002, AudioTypes: codecs, MvAdjust: mv, MovieDbID: tmdb, Author: author}
}

// request with the suggested defaults: cuts + boosts, 50 %, cap +3 dB
func defaultRequest(tmdb string, codec models.CodecName) *models.BeqSearchRequest {
	return &models.BeqSearchRequest{
		TMDB:                tmdb,
		Year:                2002,
		Codec:               codec,
		MediaType:           models.MediaTypeMovie,
		Devices:             []string{"master"},
		Slots:               []int{1},
		MVMode:              models.MVModeCutsAndBoosts,
		MVBoostScalePercent: models.DefaultMVBoostScalePercent,
		MVBoostCapDB:        models.DefaultMVBoostCapDB,
	}
}

// ---- change 4: MV rules (pure function) ----

func TestAdjustMV(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		raw   float64
		mode  string
		scale float64
		cap   float64
		want  float64
	}{
		{"catch me if you can +8 with defaults -> +3", 8, models.MVModeCutsAndBoosts, 50, 3, 3},
		{"boost under the cap is scaled", 4, models.MVModeCutsAndBoosts, 50, 3, 2},
		{"scaled boost rounds DOWN to 0.5 dB", 4.5, models.MVModeCutsAndBoosts, 50, 3, 2},
		{"scaled boost on the grid is kept", 5, models.MVModeCutsAndBoosts, 50, 3, 2.5},
		{"cap applies after the percentage", 19.5, models.MVModeCutsAndBoosts, 100, 6, 6},
		{"100 % and cap 12 passes catalog max +19.5 as +12", 19.5, models.MVModeCutsAndBoosts, 100, 12, 12},
		{"cap 0 means no boosts", 8, models.MVModeCutsAndBoosts, 50, 0, 0},
		{"scale 0 means no boosts", 8, models.MVModeCutsAndBoosts, 0, 3, 0},
		{"scale above 100 is clamped", 2, models.MVModeCutsAndBoosts, 300, 12, 2},
		{"cuts apply in full in cuts+boosts", -10.5, models.MVModeCutsAndBoosts, 50, 3, -10.5},
		{"cuts are not scaled or capped", -1.5, models.MVModeCutsAndBoosts, 10, 0, -1.5},
		{"cuts only: boost dropped", 8, models.MVModeCutsOnly, 50, 3, 0},
		{"cuts only: cut kept in full", -3, models.MVModeCutsOnly, 50, 3, -3},
		{"off: boost dropped", 8, models.MVModeOff, 50, 3, 0},
		{"off: cut dropped", -3, models.MVModeOff, 50, 3, 0},
		{"unknown mode behaves like cuts only (boost)", 8, "bogus", 100, 12, 0},
		{"unknown mode behaves like cuts only (cut)", -2, "bogus", 100, 12, -2},
		{"zero stays zero", 0, models.MVModeCutsAndBoosts, 50, 3, 0},
		{"NaN scale falls back to 0 dB", 8, models.MVModeCutsAndBoosts, math.NaN(), 3, 0},
		{"NaN cap falls back to 0 dB", 8, models.MVModeCutsAndBoosts, 50, math.NaN(), 0},
		{"cut below the ezBEQ range is clamped to -72", -80, models.MVModeCutsOnly, 50, 3, -72},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, AdjustMV(tc.raw, tc.mode, tc.scale, tc.cap))
		})
	}
}

// ---- change 1 + 4: what actually gets sent to the miniDSP ----

func TestLoadCatchMeIfYouCanDefaults(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{entry("cmiyc", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1")})
	c := f.client(t)

	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	require.NoError(t, c.LoadBeqProfile(m))

	assert.Equal(t, []float64{3, 3}, f.lastGains(t, "master"), "+8 dB at 50 % = +4, capped to +3")
	assert.Equal(t, "cmiyc", f.lastEntry(t, "master"))
	assert.Equal(t, 3.0, c.CurrentMasterVolume, "cache must hold the ADJUSTED gain")
	assert.Equal(t, "cmiyc", c.CurrentEntryID)
	assert.Equal(t, 8.0, m.MVAdjust, "request keeps the catalog value for reference")
}

func TestLoadMVOffSendsZeroGain(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{
		entry("boost", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1"),
		entry("cut", "aron7awol", -4, "999", "DTS-HD MA 5.1"),
	})
	c := f.client(t)

	for _, tmdb := range []string{catchMeTMDB, "999"} {
		m := defaultRequest(tmdb, "DTS-HD MA 5.1")
		m.MVMode = models.MVModeOff
		require.NoError(t, c.LoadBeqProfile(m))
		assert.Equal(t, []float64{0, 0}, f.lastGains(t, "master"), "MV off must send 0 dB gains (tmdb %s)", tmdb)
		assert.Equal(t, 0.0, c.CurrentMasterVolume)
	}
}

func TestLoadCutsOnly(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{
		entry("boost", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1"),
		entry("cut", "aron7awol", -4, "999", "DTS-HD MA 5.1"),
	})
	c := f.client(t)

	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.MVMode = models.MVModeCutsOnly
	require.NoError(t, c.LoadBeqProfile(m))
	assert.Equal(t, []float64{0, 0}, f.lastGains(t, "master"))

	m = defaultRequest("999", "DTS-HD MA 5.1")
	m.MVMode = models.MVModeCutsOnly
	require.NoError(t, c.LoadBeqProfile(m))
	assert.Equal(t, []float64{-4, -4}, f.lastGains(t, "master"))
}

func TestLegacyToggleMapsToMode(t *testing.T) {
	t.Parallel()
	// configs saved before MV modes existed have an empty mode: derive it from the old checkbox
	assert.Equal(t, models.MVModeOff, models.EZBEQConfig{AdjustMasterVolumeWithProfile: false}.EffectiveMVMode())
	assert.Equal(t, models.MVModeCutsAndBoosts, models.EZBEQConfig{AdjustMasterVolumeWithProfile: true}.EffectiveMVMode())
	// an explicit mode wins over the legacy toggle
	assert.Equal(t, models.MVModeCutsOnly, models.EZBEQConfig{AdjustMasterVolumeWithProfile: false, MVMode: "cuts"}.EffectiveMVMode())
	assert.Equal(t, models.MVModeOff, models.EZBEQConfig{AdjustMasterVolumeWithProfile: true, MVMode: " OFF "}.EffectiveMVMode())
	assert.Equal(t, models.MVModeCutsOnly, models.EZBEQConfig{MVMode: "garbage"}.EffectiveMVMode())
}

// ---- change 1: unload resets ----

func TestUnloadDeletesEverySlot(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, nil)
	c := f.client(t)

	require.NoError(t, c.UnloadBeqProfile(&models.BeqSearchRequest{Devices: []string{"master"}, Slots: []int{1, 3}}))
	// empty slot list: must still unload slot 1, the same default loading uses
	require.NoError(t, c.UnloadBeqProfile(&models.BeqSearchRequest{Devices: []string{"master"}}))

	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t, []string{
		"/api/1/devices/master/filter/1",
		"/api/1/devices/master/filter/3",
		"/api/1/devices/master/filter/1",
	}, f.deletes)
}

// ---- change 2: preferred authors are a priority order ----

func TestAuthorPriority(t *testing.T) {
	t.Parallel()
	// ezBEQ returns these in no particular order
	catalog := []models.BeqCatalog{
		entry("mobe", "mobe1969", -1, catchMeTMDB, "DTS-HD MA 5.1"),
		entry("remix", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1"),
		entry("aron", "aron7awol", -2, catchMeTMDB, "DTS-HD MA 5.1"),
	}
	tests := []struct {
		preferred string
		want      string
	}{
		{"aron7awol, mobe1969", "aron"},
		{"mobe1969,aron7awol", "mobe"},
		{"remixmark", "remix"},
		{"  REMIXMARK , mobe1969 ", "remix"}, // case and spaces don't matter
		{"kaelaria, mobe1969", "mobe"},       // first listed author has no BEQ: next listed one
		{"kaelaria", "mobe"},                 // none listed have one: fall back to anyone, ezBEQ order
		{"", "mobe"},                         // empty list: anyone
		{"none", "mobe"},                     // legacy "none": anyone
		{"t1g8rsfan, halcyon888, aron7awol", "aron"},
	}
	for _, tc := range tests {
		t.Run(tc.preferred, func(t *testing.T) {
			t.Parallel()
			f := newFakeEzbeq(t, catalog)
			c := f.client(t)
			m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
			m.PreferredAuthor = tc.preferred
			require.NoError(t, c.LoadBeqProfile(m))
			assert.Equal(t, tc.want, f.lastEntry(t, "master"))
			// the search must not restrict authors any more
			f.mu.Lock()
			for _, q := range f.searches {
				assert.Empty(t, q["authors"], "search must include all authors")
			}
			f.mu.Unlock()
		})
	}
}

func TestAuthorPriorityKeepsCodecAndEditionMatching(t *testing.T) {
	t.Parallel()
	pref := entry("aron-atmos", "aron7awol", 0, catchMeTMDB, "Atmos")
	prefWrongEdition := entry("aron-ext", "aron7awol", 0, catchMeTMDB, "DTS-HD MA 5.1")
	prefWrongEdition.Edition = "Extended Cut"
	fallback := entry("mobe", "mobe1969", -1, catchMeTMDB, "DTS-HD MA 5.1")

	f := newFakeEzbeq(t, []models.BeqCatalog{pref, prefWrongEdition, fallback})
	c := f.client(t)
	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.PreferredAuthor = "aron7awol"
	m.Edition = models.EditionTheatrical
	require.NoError(t, c.LoadBeqProfile(m))
	// aron7awol's entries are the wrong codec / wrong edition, so the fallback author is used
	assert.Equal(t, "mobe", f.lastEntry(t, "master"))
}

// ---- change 3: blacklist ----

func TestAuthorBlacklistWinsOverPreferred(t *testing.T) {
	t.Parallel()
	catalog := []models.BeqCatalog{
		entry("remix", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1"),
		entry("mobe", "mobe1969", -1, catchMeTMDB, "DTS-HD MA 5.1"),
	}
	f := newFakeEzbeq(t, catalog)
	c := f.client(t)
	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.PreferredAuthor = "remixmark, mobe1969"
	m.BlacklistAuthor = "RemixMark"
	require.NoError(t, c.LoadBeqProfile(m))
	assert.Equal(t, "mobe", f.lastEntry(t, "master"))
}

func TestAuthorBlacklistOnlyMatchIsNotLoaded(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{entry("remix", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1")})
	c := f.client(t)
	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.BlacklistAuthor = "remixmark, bombaycat007"
	assert.Error(t, c.LoadBeqProfile(m))
	assert.Equal(t, 0, f.patchCount(), "nothing may be sent to the miniDSP")
}

func TestRankByAuthor(t *testing.T) {
	t.Parallel()
	in := []models.BeqCatalog{
		{ID: "1", Author: "mobe1969"},
		{ID: "2", Author: "kaelaria"},
		{ID: "3", Author: "aron7awol"},
		{ID: "4", Author: "remixmark"},
		{ID: "5", Author: "mikejl"},
	}
	ids := func(es []models.BeqCatalog) []string {
		out := []string{}
		for _, e := range es {
			out = append(out, e.ID)
		}
		return out
	}
	assert.Equal(t, []string{"3", "1", "2", "5"}, ids(rankByAuthor(in, "aron7awol, mobe1969", "remixmark")))
	assert.Equal(t, []string{"1", "2", "3", "4", "5"}, ids(rankByAuthor(in, "", "")))
	assert.Equal(t, []string{"2", "3", "5"}, ids(rankByAuthor(in, "mobe1969", "mobe1969, remixmark")))
	assert.Len(t, in, 5, "input must not be modified")
}

// ---- resume path ----

func TestResumeUsesAdjustedGainWithoutRescaling(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{entry("cmiyc", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1")})
	c := f.client(t)

	// play: search + adjust (+8 -> +3)
	require.NoError(t, c.LoadBeqProfile(defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")))
	require.Equal(t, 1, f.searchCount())

	// resume from the cache: must send +3 again, not 50 % of +3 and not the catalog's +8
	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.SkipSearch = true
	m.EntryID = c.CurrentEntryID
	m.MVAdjust = c.CurrentMasterVolume
	require.NoError(t, c.LoadBeqProfile(m))
	assert.Equal(t, []float64{3, 3}, f.lastGains(t, "master"))
	assert.Equal(t, "cmiyc", f.lastEntry(t, "master"))
	assert.Equal(t, 1, f.searchCount(), "resume must not search again")
	assert.Equal(t, 3.0, c.CurrentMasterVolume)
}

func TestResumeWithZeroAdjustedGainSkipsSearch(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{entry("cmiyc", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1")})
	c := f.client(t)

	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.MVMode = models.MVModeOff
	require.NoError(t, c.LoadBeqProfile(m))
	require.Equal(t, 0.0, c.CurrentMasterVolume)

	// upstream re-searched whenever the cached MV was 0; a 0 dB adjusted gain is valid now
	r := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	r.SkipSearch = true
	r.EntryID = c.CurrentEntryID
	r.MVAdjust = c.CurrentMasterVolume
	require.NoError(t, c.LoadBeqProfile(r))
	assert.Equal(t, 1, f.searchCount())
	assert.Equal(t, []float64{0, 0}, f.lastGains(t, "master"))
}

func TestResumeWithoutEntryFallsBackToSearch(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, []models.BeqCatalog{entry("cmiyc", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1")})
	c := f.client(t)

	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.SkipSearch = true // but nothing cached
	m.MVAdjust = 99     // must be ignored
	require.NoError(t, c.LoadBeqProfile(m))
	assert.Equal(t, 1, f.searchCount())
	assert.Equal(t, []float64{3, 3}, f.lastGains(t, "master"))
}

// ---- settings -> request ----

// not parallel: changes the shared config, and restores it. Go runs this before the parallel tests start.
func TestNewRequestReadsMVAndAuthorSettings(t *testing.T) {
	cf := config.GetConfig()
	var orig models.EZBEQConfig
	require.NoError(t, cf.LoadConfig(context.Background(), &orig))
	t.Cleanup(func() { _ = cf.SaveConfig(&orig) })

	f := newFakeEzbeq(t, nil)
	c := f.client(t)

	cfg := orig
	cfg.PreferredAuthor = "aron7awol, mobe1969"
	cfg.BlacklistAuthor = "remixmark"
	cfg.MVMode = models.MVModeCutsAndBoosts
	cfg.MVBoostScalePercent = 50
	cfg.MVBoostCapDB = 3
	require.NoError(t, cf.SaveConfig(&cfg))

	r := c.NewRequest(context.Background(), false, 2002, models.MediaTypeMovie, models.EditionNone, catchMeTMDB, "DTS-HD MA 5.1")
	require.NotNil(t, r)
	assert.Equal(t, "aron7awol, mobe1969", r.PreferredAuthor)
	assert.Equal(t, "remixmark", r.BlacklistAuthor)
	assert.Equal(t, models.MVModeCutsAndBoosts, r.MVMode)
	assert.Equal(t, 50.0, r.MVBoostScalePercent)
	assert.Equal(t, 3.0, r.MVBoostCapDB)

	// legacy config: mode never set and the old checkbox off -> MV off (the setting is now respected)
	cfg.MVMode = ""
	cfg.AdjustMasterVolumeWithProfile = false
	require.NoError(t, cf.SaveConfig(&cfg))
	r = c.NewRequest(context.Background(), false, 2002, models.MediaTypeMovie, models.EditionNone, catchMeTMDB, "DTS-HD MA 5.1")
	assert.Equal(t, models.MVModeOff, r.MVMode)
}
