package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/require"
)

func beqRouter(t *testing.T) (*gin.Engine, *beqstore.Store) {
	t.Helper()
	// no background re-checks: they would outlive the test and use the shared test settings
	old := runRecheck
	runRecheck = func(func()) {}
	t.Cleanup(func() { runRecheck = old })
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	st, err := beqstore.Init(db)
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerBeqRoutes(r)
	return r, st
}

func call(t *testing.T, r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestReviewQueueApproveKinds(t *testing.T) {
	r, st := beqRouter(t)
	// blank BEQ for an edition file -> approving adds an also-good-for-this-cut fix
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "cr", Digest: "d", TitleKey: "x:1", Title: "Casino Royale", Kind: string(beq.HoldBlankEdition), RelabelTo: "extended"})
	w := call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"cr","digest":"d","titleKey":"x:1"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	fixes, _ := st.Fixes()
	require.Len(t, fixes, 1)
	require.Equal(t, "also_cut", fixes[0].Kind)
	require.Equal(t, "extended", fixes[0].Value)

	// tie -> approving the pick records a decision for that entry
	_, _ = st.Enqueue(beqstore.QueueItem{
		EntryID: "a", Digest: "da", TitleKey: "x:2", Title: "13th Warrior", Kind: string(beq.HoldTie),
		Ties: []beq.Entry{{ID: "a", Digest: "da"}, {ID: "b", Digest: "db"}},
	})
	w = call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"a","digest":"da","titleKey":"x:2","pickId":"b"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	d, _ := st.Decisions("", nil)
	require.True(t, d.ByEntry["b"].Approved)

	// warning -> block
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "w", Digest: "dw", TitleKey: "x:3", Kind: string(beq.HoldWarning), Text: "Author warning: DO NOT USE UNTIL AFTER 40 SECONDS"})
	w = call(t, r, http.MethodPost, "/api/beq/queue/block", `{"entryId":"w","digest":"dw","titleKey":"x:3"}`)
	require.Equal(t, http.StatusOK, w.Code)
	d, _ = st.Decisions("", nil)
	require.False(t, d.ByEntry["w"].Approved)

	// approve recommended only takes informational warnings
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "i", Digest: "di", TitleKey: "x:4", Kind: string(beq.HoldWarning), Text: "Author warning: +3MV"})
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "t", Digest: "dt", TitleKey: "x:5", Kind: string(beq.HoldWarning), Text: "Author warning: Good if you remove first minute and last minute"})
	w = call(t, r, http.MethodPost, "/api/beq/queue/approve-recommended", ``)
	var res map[string]int
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	require.Equal(t, 1, res["approved"])

	pending := call(t, r, http.MethodGet, "/api/beq/queue?status=pending", "")
	var items []beqstore.QueueItem
	_ = json.Unmarshal(pending.Body.Bytes(), &items)
	require.Len(t, items, 1)
	require.Equal(t, "t", items[0].EntryID)
}

func TestFixAndOverrideEndpoints(t *testing.T) {
	r, st := beqRouter(t)
	require.Equal(t, http.StatusBadRequest, call(t, r, http.MethodPost, "/api/beq/fixes", `{"entryId":"x","kind":"relabel"}`).Code)
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/fixes", `{"entryId":"x","kind":"extra_codec","value":"DTS-HD MA 5.1"}`).Code)
	fixes, _ := st.Fixes()
	require.Len(t, fixes, 1)
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/fixes/1", `{"enabled":false}`).Code)
	fixes, _ = st.Fixes()
	require.False(t, fixes[0].Enabled)

	require.Equal(t, http.StatusBadRequest, call(t, r, http.MethodPost, "/api/beq/override", `{"titleKey":"tmdb:1","mode":"pin"}`).Code)
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/override", `{"titleKey":"tmdb:1","mode":"pin","entryId":"e","digest":"d"}`).Code)
	o, _ := st.Override("tmdb:1")
	require.Equal(t, beq.OverridePin, o.Mode)
	d, _ := st.Decisions("", nil)
	require.True(t, d.ByEntry["e"].Approved, "pinning approves the BEQ")
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/override", `{"titleKey":"tmdb:1","mode":""}`).Code)
	o, _ = st.Override("tmdb:1")
	require.Nil(t, o)
}

func TestApproveCutForPlainAndClassify(t *testing.T) {
	r, st := beqRouter(t)
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "an", Digest: "d", TitleKey: "x:9", Title: "Apocalypse Now", Kind: string(beq.HoldCutForPlain)})
	w := call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"an","digest":"d","titleKey":"x:9"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	fixes, _ := st.Fixes()
	found := false
	for _, f := range fixes {
		if f.EntryID == "an" && f.Kind == "also_cut" && f.Value == "" && f.Enabled {
			found = true
		}
	}
	require.True(t, found, "%+v", fixes)

	w = call(t, r, http.MethodGet, "/api/beq/classify?path="+url.QueryEscape("/media/Movies/Agatha.All.Along.103.Through.Many.Miles.mkv"), "")
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"kind":"episode"`)
	require.Contains(t, w.Body.String(), `"show":"Agatha All Along"`)
	w = call(t, r, http.MethodGet, "/api/beq/classify?title="+url.QueryEscape("Iron Man Post Credits Scene"), "")
	require.Contains(t, w.Body.String(), `"film":"Iron Man"`)
}

func TestValidateEZBEQConfig(t *testing.T) {
	require.NoError(t, validateEZBEQConfig(&models.EZBEQConfig{MediaFolders: "/movies = movies; /tv = tv"}))
	require.Error(t, validateEZBEQConfig(&models.EZBEQConfig{MediaFolders: "/movies = skip"}))
	require.Error(t, validateEZBEQConfig(&models.EZBEQConfig{EpisodeFilePatterns: "("}))
	require.Error(t, validateEZBEQConfig(&models.EZBEQConfig{EpisodeFilePatterns: `^(?P<show>.+)\.(\d)`}))
	require.Error(t, validateEZBEQConfig(&models.EZBEQConfig{KodiPort: "80a"}))
}

func TestKodiTest(t *testing.T) {
	r, _ := beqRouter(t)
	kodiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = w.Write([]byte(`{"result":[]}`))
	}))
	defer kodiSrv.Close()
	w := call(t, r, http.MethodPost, "/api/beq/kodi/test", `{"address":"`+kodiSrv.URL+`"}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"ok":true`)
	require.Contains(t, w.Body.String(), "nothing playing")
	w = call(t, r, http.MethodPost, "/api/beq/kodi/test", `{"address":"127.0.0.1","port":"1"}`)
	require.Contains(t, w.Body.String(), `"ok":false`)
	require.Contains(t, w.Body.String(), "127.0.0.1:1")
}

func TestBlockScopeAndUndo(t *testing.T) {
	r, st := beqRouter(t)
	// cut item: block is for this file only
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "lw", Digest: "d", TitleKey: "plex:p", Title: "Lethal Weapon", Kind: string(beq.HoldCutForPlain)})
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "lw", Digest: "d", TitleKey: "plex:q", Title: "Lethal Weapon (other copy)", Kind: string(beq.HoldCutForPlain)})
	w := call(t, r, http.MethodPost, "/api/beq/queue/block", `{"entryId":"lw","digest":"d","titleKey":"plex:p"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	d, _ := st.Decisions("", nil)
	_, global := d.ByEntry["lw"]
	require.False(t, global, "a cut block must not block the BEQ for every file")
	other, _ := st.QueueItemFor("lw", "d", "plex:q")
	require.Equal(t, "pending", other.Status)
	// approve one file: only that item is approved
	w = call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"lw","digest":"d","titleKey":"plex:q"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	blocked, _ := st.QueueItemFor("lw", "d", "plex:p")
	require.Equal(t, "blocked", blocked.Status)
	// undo the approval: the fix goes, the item waits again
	w = call(t, r, http.MethodPost, "/api/beq/queue/undo", `{"entryId":"lw","digest":"d","titleKey":"plex:q"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	fixes, _ := st.Fixes()
	for _, f := range fixes {
		require.False(t, f.EntryID == "lw", "fix left behind: %+v", f)
	}
	it, _ := st.QueueItemFor("lw", "d", "plex:q")
	require.Equal(t, "pending", it.Status)
	// undo a global approval of an AI BEQ
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "ai", Digest: "d", TitleKey: "plex:a", Kind: string(beq.HoldAI)})
	call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"ai","digest":"d","titleKey":"plex:a"}`)
	call(t, r, http.MethodPost, "/api/beq/queue/undo", `{"entryId":"ai","digest":"d","titleKey":"plex:a"}`)
	d, _ = st.Decisions("", nil)
	_, still := d.ByEntry["ai"]
	require.False(t, still)
}

// a season 0 special: approve pins the series BEQ for that special's file only; undo un-pins; block is per file
func TestApproveSpecial(t *testing.T) {
	r, st := beqRouter(t)
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "bob", Digest: "d", TitleKey: "plex:32296", Title: "Band of Brothers · Episode 3", Kind: string(beq.HoldSpecial)})
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "bob", Digest: "d", TitleKey: "plex:32298", Title: "Band of Brothers · Episode 99", Kind: string(beq.HoldSpecial)})
	w := call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"bob","digest":"d","titleKey":"plex:32296"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	o, _ := st.Override("plex:32296")
	require.NotNil(t, o)
	require.Equal(t, "pin", string(o.Mode))
	require.Equal(t, "bob", o.EntryID)
	other, _ := st.Override("plex:32298")
	require.Nil(t, other, "approving one special must not pin the others")
	d, _ := st.Decisions("", nil)
	_, global := d.ByEntry["bob"]
	require.False(t, global, "a special approval must not approve the series BEQ everywhere")
	w = call(t, r, http.MethodPost, "/api/beq/queue/undo", `{"entryId":"bob","digest":"d","titleKey":"plex:32296"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	o, _ = st.Override("plex:32296")
	require.Nil(t, o)
	w = call(t, r, http.MethodPost, "/api/beq/queue/block", `{"entryId":"bob","digest":"d","titleKey":"plex:32298"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	d, _ = st.Decisions("plex:32298", nil)
	require.Equal(t, "d", d.TitleBlocks["bob"])
	d, _ = st.Decisions("plex:32296", nil)
	_, blockedHere := d.TitleBlocks["bob"]
	require.False(t, blockedHere, "a special block is for that file only")
}

func TestBulkAndUHDMix(t *testing.T) {
	r, st := beqRouter(t)
	for _, id := range []string{"ai1", "ai2"} {
		_, _ = st.Enqueue(beqstore.QueueItem{EntryID: id, Digest: "d", TitleKey: "x:" + id, Kind: string(beq.HoldAI)})
	}
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "w", Digest: "d", TitleKey: "x:w", Kind: string(beq.HoldWarning), Text: "Author warning: x"})
	_, _ = st.Enqueue(beqstore.QueueItem{EntryID: "u", Digest: "du", TitleKey: "x:u", Kind: string(beq.HoldUHDMix),
		Ties: []beq.Entry{{ID: "u", Digest: "du"}, {ID: "v", Digest: "dv"}}})

	// ties can't be bulk-approved; unknown kinds and actions are refused
	require.Equal(t, http.StatusBadRequest, call(t, r, http.MethodPost, "/api/beq/queue/bulk", `{"kind":"uhd_mix","action":"approve"}`).Code)
	require.Equal(t, http.StatusBadRequest, call(t, r, http.MethodPost, "/api/beq/queue/bulk", `{"kind":"nope","action":"approve"}`).Code)
	require.Equal(t, http.StatusBadRequest, call(t, r, http.MethodPost, "/api/beq/queue/bulk", `{"kind":"ai","action":"delete"}`).Code)

	w := call(t, r, http.MethodPost, "/api/beq/queue/bulk", `{"kind":"ai","action":"approve"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var res map[string]int
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	require.Equal(t, 2, res["done"])
	d, _ := st.Decisions("", nil)
	require.True(t, d.ByEntry["ai1"].Approved)
	require.True(t, d.ByEntry["ai2"].Approved)
	_, warned := d.ByEntry["w"]
	require.False(t, warned, "only the chosen kind")

	// a UHD mix item is approved by picking one of the pair
	w = call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"u","digest":"du","titleKey":"x:u","pickId":"v"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	d, _ = st.Decisions("", nil)
	require.True(t, d.ByEntry["v"].Approved)
	require.Equal(t, http.StatusBadRequest, call(t, r, http.MethodPost, "/api/beq/queue/approve", `{"entryId":"u","digest":"du","titleKey":"x:u","pickId":"zz"}`).Code)
}

func TestOverrideNotes(t *testing.T) {
	r, st := beqRouter(t)
	require.Equal(t, http.StatusNotFound, call(t, r, http.MethodPost, "/api/beq/override/note", `{"titleKey":"plex:1","note":"x"}`).Code)
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/override", `{"titleKey":"plex:1","mode":"pin","entryId":"e","digest":"d","title":"Ronin","label":"mobe1969 · DTS-HD MA 5.1"}`).Code)
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/override/note", `{"titleKey":"plex:1","note":"  UHD disc  "}`).Code)
	// changing the override keeps the note
	require.Equal(t, http.StatusOK, call(t, r, http.MethodPost, "/api/beq/override", `{"titleKey":"plex:1","mode":"never","title":"Ronin"}`).Code)
	w := call(t, r, http.MethodGet, "/api/beq/overrides", "")
	var rows []beqstore.OverrideRow
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &rows))
	require.Len(t, rows, 1)
	require.Equal(t, "never", rows[0].Mode)
	require.Equal(t, "UHD disc", rows[0].Note)
	_ = st
}

func TestActiveNothingPlaying(t *testing.T) {
	r, _ := beqRouter(t)
	w := call(t, r, http.MethodGet, "/api/beq/active", ``)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var res struct {
		Active struct {
			Playing bool `json:"playing"`
		} `json:"active"`
		Queue []beqstore.QueueItem `json:"queue"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	require.False(t, res.Active.Playing)
	require.Nil(t, res.Queue)
}
