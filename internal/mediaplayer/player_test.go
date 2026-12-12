package mediaplayer

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	l "log"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/database"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq/ezbeqtest"
	"github.com/iloveicedgreentea/go-plex/internal/homeassistant"
	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end through the play/pause handlers: what reaches ezBEQ and how many notifications Home Assistant gets.

func TestMain(m *testing.M) {
	db, err := database.GetDB(":memory:")
	if err != nil {
		l.Fatalf("Failed to open database: %v", err)
	}
	// every new connection to :memory: is a separate database: keep one
	db.SetMaxOpenConns(1)
	if err := database.RunMigrations(db); err != nil {
		l.Fatalf("Failed to run migrations: %v", err)
	}
	if err := config.InitConfig(db); err != nil {
		l.Fatalf("Failed to init config: %v", err)
	}
	cf := config.GetConfig()
	if err := cf.SaveConfig(&models.EZBEQConfig{
		Enabled: true, NotifyOnLoad: true, NotifyOnUnLoad: true, Slots: []int{1},
		MVMode: models.MVModeCutsAndBoosts, MVBoostScalePercent: 50, MVBoostCapDB: 3,
	}); err != nil {
		l.Fatalf("Failed to save ezbeq config: %v", err)
	}
	if err := cf.SaveConfig(&models.HomeAssistantConfig{Enabled: true, NotifyEndpointName: "notify.kodi"}); err != nil {
		l.Fatalf("Failed to save HA config: %v", err)
	}
	code := m.Run()
	_ = db.Close()
	os.Exit(code)
}

// fake Home Assistant that records notifications
type fakeHA struct {
	srv  *httptest.Server
	mu   sync.Mutex
	msgs []string
}

func newFakeHA(t *testing.T) *fakeHA {
	h := &fakeHA{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/services/notify/") {
			body, _ := io.ReadAll(r.Body)
			h.mu.Lock()
			h.msgs = append(h.msgs, string(body))
			h.mu.Unlock()
		}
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

type env struct {
	t   *testing.T
	f   *ezbeqtest.Fake
	ha  *fakeHA
	ctx context.Context
}

func newEnv(t *testing.T) *env {
	return &env{t: t, ha: newFakeHA(t), ctx: context.Background(), f: ezbeqtest.New(t, []models.BeqCatalog{
		{ID: "cmiyc", Title: "Catch Me If You Can", Year: 2002, AudioTypes: []string{"DTS-HD MA 5.1"}, MvAdjust: 8, MovieDbID: "640", Author: "remixmark"},
		{ID: "other", Title: "Other", Year: 2010, AudioTypes: []string{"DTS-HD MA 5.1"}, MvAdjust: -2, MovieDbID: "999", Author: "mobe1969"},
	})}
}

// event runs one webhook event the way the event loop does: new clients, fresh ezBEQ status, new request
func (e *env) event(action models.Action, tmdb string, mediaType models.MediaType) error {
	e.t.Helper()
	scheme, host, port := e.f.Addr()
	hc := retryablehttp.NewClient()
	hc.RetryMax = 0
	hc.Logger = nil
	beq := &ezbeq.BeqClient{Scheme: scheme, ServerURL: host, Port: port, HTTPClient: hc}
	require.NoError(e.t, beq.GetStatus())
	req := beq.NewRequest(e.ctx, false, 2002, mediaType, models.EditionNone, tmdb, "DTS-HD MA 5.1")
	require.NotNil(e.t, req)
	ev := &models.Event{Action: action, Metadata: models.Metadata{Type: mediaType, TMDB: tmdb, Title: "t", Year: 2002}}
	var wg sync.WaitGroup
	switch action {
	case models.ActionPlay:
		return HandlePlay(e.ctx, ev, &wg, beq, e.ha.client(), req)
	case models.ActionResume:
		return HandleResume(e.ctx, ev, &wg, beq, e.ha.client(), req)
	case models.ActionPause:
		return HandlePause(e.ctx, ev, &wg, beq, e.ha.client(), req)
	case models.ActionStop:
		return HandleStop(e.ctx, ev, &wg, beq, e.ha.client(), req)
	}
	return nil
}

func TestPlayThenResumeGivesOneLoadAndOneNotification(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.event(models.ActionPlay, "640", models.MediaTypeMovie))
	require.NoError(t, e.event(models.ActionResume, "640", models.MediaTypeMovie))
	require.NoError(t, e.event(models.ActionPlay, "640", models.MediaTypeMovie)) // duplicate webhook

	assert.Len(t, e.f.Patches(), 1, "one load")
	assert.Empty(t, e.f.Deletes(), "no unload in between")
	assert.Len(t, e.ha.messages(), 1, "one notification")
	assert.Contains(t, e.ha.messages()[0], "BEQ Profile")
	// the catalogue MV (+3 here) is never applied to the miniDSP: input gain stays at the normal 0 dB
	assert.Equal(t, []float64{0, 0}, e.f.Patches()[0].Slots[0].Gains)
}

func TestPauseResumeNotifiesUnloadAndLoad(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.event(models.ActionPlay, "640", models.MediaTypeMovie))
	require.NoError(t, e.event(models.ActionPause, "640", models.MediaTypeMovie))
	require.NoError(t, e.event(models.ActionPause, "640", models.MediaTypeMovie)) // duplicate: nothing loaded any more
	require.NoError(t, e.event(models.ActionResume, "640", models.MediaTypeMovie))

	msgs := e.ha.messages()
	require.Len(t, msgs, 3, "loaded, unloaded, loaded: %v", msgs)
	assert.Contains(t, msgs[1], "Unloaded")
	assert.Len(t, e.f.Patches(), 2)
}

func TestNewTitleWithoutBEQUnloadsPrevious(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.event(models.ActionPlay, "640", models.MediaTypeMovie))
	// next title has no BEQ: the previous BEQ must not stay loaded
	assert.Error(t, e.event(models.ActionPlay, "12345", models.MediaTypeMovie))
	assert.Equal(t, []string{"/api/1/devices/master/filter/1"}, e.f.Deletes())
	assert.Len(t, e.ha.messages(), 1, "only the first load notified")
}

func TestNewTitleReplacesPrevious(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.event(models.ActionPlay, "640", models.MediaTypeMovie))
	require.NoError(t, e.event(models.ActionPlay, "999", models.MediaTypeMovie))
	p := e.f.Patches()
	require.Len(t, p, 2)
	assert.Equal(t, "other", p[1].Slots[0].Entry)
	assert.Equal(t, []float64{0, 0}, p[1].Slots[0].Gains, "MV is not applied")
	assert.Len(t, e.ha.messages(), 2)
}

func TestTVShowWithTVBEQDisabledUnloadsPrevious(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.event(models.ActionPlay, "640", models.MediaTypeMovie))
	require.NoError(t, e.event(models.ActionPlay, "999", models.MediaTypeShow))
	assert.Equal(t, []string{"/api/1/devices/master/filter/1"}, e.f.Deletes())
	assert.Len(t, e.f.Patches(), 1)
}
