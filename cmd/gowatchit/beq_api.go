package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqflow"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/kodi"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/internal/plex"
)

// BEQ review queue, fixes, overrides and current matches

func registerBeqRoutes(r *gin.Engine) {
	g := r.Group("/api/beq")
	g.GET("/matches", beqMatches)
	g.GET("/scan", func(c *gin.Context) { c.JSON(http.StatusOK, beqflow.ScanState()) })
	g.POST("/scan", beqStartScan)
	g.POST("/recheck", beqRecheck)
	g.GET("/queue", beqQueue)
	g.POST("/queue/approve", beqApprove)
	g.POST("/queue/block", beqBlock)
	g.POST("/queue/undo", beqUndo)
	g.POST("/queue/approve-recommended", beqApproveRecommended)
	g.POST("/queue/bulk", beqBulk)
	g.GET("/decisions", beqDecisions)
	g.DELETE("/decisions/:entry", beqUndecide)
	g.GET("/fixes", beqFixes)
	g.POST("/fixes", beqAddFix)
	g.POST("/fixes/:id", beqSetFix)
	g.DELETE("/fixes/:id", beqDeleteFix)
	g.POST("/override", beqOverride)
	g.GET("/overrides", beqOverrides)
	g.GET("/active", beqActive)
	g.POST("/override/note", beqOverrideNote)
	g.GET("/catalogue", beqCatalogue)
	g.GET("/search", beqSearch)
	g.POST("/kodi/test", beqKodiTest)
	g.GET("/plex/libraries", beqPlexLibraries)
	g.GET("/plex/folders", beqPlexFolders)
	g.GET("/classify", func(c *gin.Context) {
		c.JSON(http.StatusOK, beqflow.Classify(c.Query("path"), c.Query("title"), config.GetEZBeqConfig()))
	})
}

func store(c *gin.Context) *beqstore.Store {
	st := beqstore.Get()
	if st == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "BEQ store not initialised"})
	}
	return st
}

func fail(c *gin.Context, code int, err error) {
	c.JSON(code, gin.H{"error": err.Error()})
}

func beqMatches(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	rows, err := st.Matches()
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, rows)
}

func beqStartScan(c *gin.Context) {
	if err := beqflow.StartScan(); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, beqflow.ErrScanRunning) {
			code = http.StatusConflict
		}
		fail(c, code, err)
		return
	}
	c.JSON(http.StatusAccepted, beqflow.ScanState())
}

type titleRef struct {
	TitleKey  string `json:"titleKey"`
	RatingKey string `json:"ratingKey"`
}

func ratingKeyOf(t titleRef) string {
	if t.RatingKey != "" {
		return t.RatingKey
	}
	return strings.TrimPrefix(t.TitleKey, "plex:")
}

func beqRecheck(c *gin.Context) {
	var t titleRef
	if err := c.ShouldBindJSON(&t); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	v, err := beqflow.Recheck(c.Request.Context(), ratingKeyOf(t))
	if err != nil {
		fail(c, http.StatusBadGateway, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

// runRecheck starts the background re-check (a variable so tests can run without background work)
var runRecheck = func(f func()) { go f() }

// recheckQuietly refreshes a title's match after a decision; failures only get logged
// If the title is playing now (and not paused), its BEQ is chosen and loaded again straight away instead.
func recheckQuietly(titleKey string) {
	runRecheck(func() {
		if beqflow.ReloadIfPlaying(titleKey) || !strings.HasPrefix(titleKey, "plex:") {
			return
		}
		if _, err := beqflow.Recheck(context.Background(), strings.TrimPrefix(titleKey, "plex:")); err != nil {
			logger.GetLogger().Warn("BEQ recheck after a decision failed", "error", err)
		}
	})
}

// beqActive: the title playing now, its latest result and its waiting review items (the Active page)
func beqActive(c *gin.Context) {
	a := beqflow.Active()
	out := gin.H{"active": a}
	if !a.Playing {
		c.JSON(http.StatusOK, out)
		return
	}
	st := store(c)
	if st == nil {
		return
	}
	m, err := st.Match(a.TitleKey)
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	if m != nil {
		out["match"] = m
	}
	items, err := st.Queue("pending")
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	mine := []beqstore.QueueItem{}
	for _, it := range items {
		if it.TitleKey == a.TitleKey {
			mine = append(mine, it)
		}
	}
	out["queue"] = mine
	c.JSON(http.StatusOK, out)
}

func beqQueue(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	items, err := st.Queue(c.Query("status"))
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

type decideReq struct {
	EntryID  string `json:"entryId"`
	Digest   string `json:"digest"`
	TitleKey string `json:"titleKey"`
	// for a tie: the entry picked (one of the item's ties)
	PickID string `json:"pickId"`
}

var errPick = errors.New("pick one of the tied BEQs")

// approveItem approves a queue item (see beqApprove); pickID is the chosen BEQ of a tie
func approveItem(st *beqstore.Store, it *beqstore.QueueItem, pickID string) error {
	var err error
	entry := beq.Entry{ID: it.EntryID, Digest: it.Digest, Title: it.Title}
	switch beq.HoldKind(it.Kind) {
	case beq.HoldBlankEdition, beq.HoldCutForPlain:
		// "also good for this cut", not a relabel: a relabel would take the BEQ away from the plain file of the same film
		if _, err := st.AddFix(beqstore.FixRow{
			EntryID: it.EntryID, Digest: it.Digest, Kind: string(beq.FixAlsoCut), Value: it.RelabelTo,
			Enabled: true, Title: it.Title, Label: it.Label, Note: "approved from the review queue",
		}); err != nil {
			return err
		}
		err = st.SetItemStatus(it.EntryID, it.Digest, it.TitleKey, "approved")
	case beq.HoldTie, beq.HoldUHDMix, beq.HoldBDMix:
		pick := pickID
		if pick == "" {
			pick = it.EntryID
		}
		found := false
		for _, t := range it.Ties {
			if t.ID == pick {
				entry, found = t, true
			}
		}
		if !found {
			return errPick
		}
		if err = st.Decide(entry, true, entry.Label()); err == nil {
			err = st.SetItemStatus(it.EntryID, it.Digest, it.TitleKey, "approved")
		}
	case beq.HoldSpecial:
		// for this special only: a pin on its file (the BEQ stays held for the show's other specials)
		err = st.SetOverride(beqstore.OverrideRow{
			TitleKey: it.TitleKey, Mode: string(beq.OverridePin), EntryID: it.EntryID,
			Digest: it.Digest, Title: it.Title, Label: it.Label,
		})
		if err == nil {
			err = st.SetItemStatus(it.EntryID, it.Digest, it.TitleKey, "approved")
		}
	case beq.HoldPinUpdated:
		err = st.SetOverride(beqstore.OverrideRow{
			TitleKey: it.TitleKey, Mode: string(beq.OverridePin), EntryID: it.EntryID,
			Digest: it.Digest, Title: it.Title, Label: it.Label,
		})
		if err == nil {
			err = st.SetItemStatus(it.EntryID, it.Digest, it.TitleKey, "approved")
		}
	default:
		err = st.Decide(entry, true, it.Label)
	}
	return err
}

// beqApprove approves a held BEQ. A blank BEQ for an edition file becomes a relabel fix; a tie approves the
// picked entry; an updated pin moves the pin to the new version.
func beqApprove(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var r decideReq
	if err := c.ShouldBindJSON(&r); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	it, err := st.QueueItemFor(r.EntryID, r.Digest, r.TitleKey)
	if err != nil || it == nil {
		fail(c, http.StatusNotFound, errors.New("queue item not found"))
		return
	}
	if err := approveItem(st, it, r.PickID); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, errPick) {
			code = http.StatusBadRequest
		}
		fail(c, code, err)
		return
	}
	recheckQuietly(it.TitleKey)
	c.JSON(http.StatusOK, gin.H{"message": "approved"})
}

// blockItem blocks a queue item's BEQ ("not for this edition" stays limited to this title)
func blockItem(st *beqstore.Store, it *beqstore.QueueItem) error {
	if beqstore.TitleScoped(it.Kind) {
		// "not for this cut": the BEQ stays available for the film's other files
		return st.SetItemStatus(it.EntryID, it.Digest, it.TitleKey, "blocked")
	}
	return st.Decide(beq.Entry{ID: it.EntryID, Digest: it.Digest, Title: it.Title}, false, it.Label)
}

func beqBlock(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var r decideReq
	if err := c.ShouldBindJSON(&r); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	it, err := st.QueueItemFor(r.EntryID, r.Digest, r.TitleKey)
	if err != nil || it == nil {
		fail(c, http.StatusNotFound, errors.New("queue item not found"))
		return
	}
	if err := blockItem(st, it); err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	recheckQuietly(it.TitleKey)
	c.JSON(http.StatusOK, gin.H{"message": "blocked"})
}

// beqUndo puts an approved or blocked queue item back to waiting, undoing what the approval or block did
func beqUndo(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var r decideReq
	if err := c.ShouldBindJSON(&r); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	it, err := st.QueueItemFor(r.EntryID, r.Digest, r.TitleKey)
	if err != nil || it == nil {
		fail(c, http.StatusNotFound, errors.New("queue item not found"))
		return
	}
	switch {
	case beq.HoldKind(it.Kind) == beq.HoldSpecial:
		if it.Status == "approved" {
			err = st.SetOverride(beqstore.OverrideRow{TitleKey: it.TitleKey, Mode: string(beq.OverrideAuto)})
		}
	case beqstore.TitleScoped(it.Kind):
		if it.Status == "approved" {
			err = st.DeleteFixFor(it.EntryID, string(beq.FixAlsoCut), it.RelabelTo)
		}
	case beq.HoldKind(it.Kind) == beq.HoldTie, beq.HoldKind(it.Kind) == beq.HoldUHDMix, beq.HoldKind(it.Kind) == beq.HoldBDMix:
		for _, t := range it.Ties {
			if err == nil {
				err = st.Undecide(t.ID, t.Digest)
			}
		}
	case beq.HoldKind(it.Kind) == beq.HoldPinUpdated:
		// the pin keeps the version it was moved to; set the title back to automatic on Current matches to undo it
	default:
		err = st.Undecide(it.EntryID, it.Digest)
	}
	if err == nil {
		err = st.SetItemStatus(it.EntryID, it.Digest, it.TitleKey, "pending")
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	recheckQuietly(it.TitleKey)
	c.JSON(http.StatusOK, gin.H{"message": "back in the queue"})
}

// warnings that only inform (an MV figure, a bit rate, a filter depth): safe to approve in one go
var informational = regexp.MustCompile(`(?i)^author warning:\s*(\+?-?\d+(\.\d+)?\s*mv|bit rate:|--?filter hits)`)

func beqApproveRecommended(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	items, err := st.Queue("pending")
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	n := 0
	for _, it := range items {
		if it.Kind != string(beq.HoldWarning) || !informational.MatchString(strings.TrimSpace(it.Text)) {
			continue
		}
		if err := st.Decide(beq.Entry{ID: it.EntryID, Digest: it.Digest, Title: it.Title}, true, it.Label); err != nil {
			fail(c, http.StatusInternalServerError, err)
			return
		}
		recheckQuietly(it.TitleKey)
		n++
	}
	c.JSON(http.StatusOK, gin.H{"approved": n})
}

// beqBulk approves or blocks every waiting queue item of one kind (not ties: each needs its own pick)
func beqBulk(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var b struct {
		Kind   string `json:"kind"`
		Action string `json:"action"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	switch beq.HoldKind(b.Kind) {
	case beq.HoldTie, beq.HoldUHDMix, beq.HoldBDMix:
		fail(c, http.StatusBadRequest, errors.New("ties need a pick each"))
		return
	case beq.HoldWarning, beq.HoldAI, beq.HoldBlankEdition, beq.HoldCutForPlain, beq.HoldSpecial, beq.HoldPinUpdated:
	default:
		fail(c, http.StatusBadRequest, errors.New("unknown kind"))
		return
	}
	if b.Action != "approve" && b.Action != "block" {
		fail(c, http.StatusBadRequest, errors.New("action must be approve or block"))
		return
	}
	items, err := st.Queue("pending")
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	n := 0
	for i := range items {
		it := &items[i]
		if it.Kind != b.Kind {
			continue
		}
		if b.Action == "approve" {
			err = approveItem(st, it, "")
		} else {
			err = blockItem(st, it)
		}
		if err != nil {
			fail(c, http.StatusInternalServerError, fmt.Errorf("after %d done: %w", n, err))
			return
		}
		recheckQuietly(it.TitleKey)
		n++
	}
	c.JSON(http.StatusOK, gin.H{"done": n})
}

func beqOverrides(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	rows, err := st.Overrides()
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, rows)
}

func beqOverrideNote(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var b struct {
		TitleKey string `json:"titleKey"`
		Note     string `json:"note"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	if err := st.SetOverrideNote(b.TitleKey, b.Note); err != nil {
		fail(c, http.StatusNotFound, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "saved"})
}

func beqDecisions(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	rows, err := st.DecisionRows()
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, rows)
}

func beqUndecide(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	if err := st.Undecide(c.Param("entry"), c.Query("digest")); err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "removed"})
}

func beqFixes(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	rows, err := st.Fixes()
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, rows)
}

func beqAddFix(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var f beqstore.FixRow
	if err := c.ShouldBindJSON(&f); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	switch beq.FixKind(f.Kind) {
	case beq.FixRelabel, beq.FixExtraCodec:
		if strings.TrimSpace(f.Value) == "" {
			fail(c, http.StatusBadRequest, errors.New("a relabel or extra codec fix needs a value"))
			return
		}
	case beq.FixExclude, beq.FixAlsoCut: // also_cut: an empty value means plain (theatrical) files
	default:
		fail(c, http.StatusBadRequest, errors.New("kind must be relabel, also_cut, exclude or extra_codec"))
		return
	}
	if strings.TrimSpace(f.EntryID) == "" {
		fail(c, http.StatusBadRequest, errors.New("entryId is required"))
		return
	}
	f.Enabled = true
	id, err := st.AddFix(f)
	if err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id})
}

func beqSetFix(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	if err := st.SetFixEnabled(id, body.Enabled); err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "saved"})
}

func beqDeleteFix(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	if err := st.DeleteFix(id); err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// beqOverride sets "Use this BEQ instead", "Never load a BEQ" or back to automatic for a title.
// Pinning a BEQ also approves it (it was the user's own choice).
func beqOverride(c *gin.Context) {
	st := store(c)
	if st == nil {
		return
	}
	var o beqstore.OverrideRow
	if err := c.ShouldBindJSON(&o); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	switch beq.OverrideMode(o.Mode) {
	case beq.OverrideAuto, beq.OverrideNever:
	case beq.OverridePin:
		if o.EntryID == "" || o.Digest == "" {
			fail(c, http.StatusBadRequest, errors.New("pick the BEQ to use"))
			return
		}
		if err := st.Decide(beq.Entry{ID: o.EntryID, Digest: o.Digest, Title: o.Title}, true, o.Label); err != nil {
			fail(c, http.StatusInternalServerError, err)
			return
		}
	default:
		fail(c, http.StatusBadRequest, errors.New("mode must be '', pin or never"))
		return
	}
	if o.TitleKey == "" {
		fail(c, http.StatusBadRequest, errors.New("titleKey is required"))
		return
	}
	if err := st.SetOverride(o); err != nil {
		fail(c, http.StatusInternalServerError, err)
		return
	}
	recheckQuietly(o.TitleKey)
	c.JSON(http.StatusOK, gin.H{"message": "saved"})
}

// beqSearch: catalogue BEQs whose title has the text, newest first, at most 50 ("Find a BEQ", to pin one by hand)
func beqSearch(c *gin.Context) {
	text := strings.TrimSpace(c.Query("text"))
	if len([]rune(text)) < 2 {
		fail(c, http.StatusBadRequest, errors.New("type at least 2 letters of the title"))
		return
	}
	bc, err := ezbeq.NewClient()
	if err != nil {
		fail(c, http.StatusBadGateway, err)
		return
	}
	q := url.Values{}
	q.Set("text", text)
	q.Set("limit", "50")
	entries, err := bc.SearchEntries(q)
	if err != nil {
		fail(c, http.StatusBadGateway, fmt.Errorf("couldn't search the BEQ catalogue in ezBEQ: %w", err))
		return
	}
	for i := range entries {
		entries[i].Filters = nil // only needed to spot placeholders; large
	}
	c.JSON(http.StatusOK, entries)
}

// beqCatalogue: the catalogue's authors, languages and audio types, for the settings pickers
func beqCatalogue(c *gin.Context) {
	bc, err := ezbeq.NewClient()
	if err != nil {
		fail(c, http.StatusBadGateway, err)
		return
	}
	m, err := bc.Meta()
	if err != nil {
		fail(c, http.StatusBadGateway, fmt.Errorf("couldn't read the BEQ catalogue from ezBEQ: %w", err))
		return
	}
	c.JSON(http.StatusOK, m)
}

func plexLibraries(c *gin.Context) ([]plex.Library, bool) {
	if !config.IsPlexEnabled() {
		fail(c, http.StatusBadRequest, errors.New("plex is not enabled in the settings"))
		return nil, false
	}
	pc, err := plex.NewClient(config.GetPlexScheme(), config.GetPlexUrl(), config.GetPlexPort())
	if err != nil {
		fail(c, http.StatusBadGateway, err)
		return nil, false
	}
	libs, err := pc.Libraries(c.Request.Context())
	if err != nil {
		fail(c, http.StatusBadGateway, fmt.Errorf("couldn't list the Plex libraries: %w", err))
		return nil, false
	}
	return libs, true
}

// beqPlexLibraries: the Plex movie and TV libraries, for the scan pickers
func beqPlexLibraries(c *gin.Context) {
	if libs, ok := plexLibraries(c); ok {
		c.JSON(http.StatusOK, libs)
	}
}

// beqPlexFolders: the library folders, plus the folders below them that hold titles seen by a scan or a play
func beqPlexFolders(c *gin.Context) {
	libs, ok := plexLibraries(c)
	if !ok {
		return
	}
	files := []string{}
	if st := beqstore.Get(); st != nil {
		rows, err := st.Matches()
		if err == nil {
			for _, raw := range rows {
				var m struct {
					Subject struct {
						Path string `json:"path"`
					} `json:"subject"`
				}
				if json.Unmarshal(raw, &m) == nil && m.Subject.Path != "" {
					files = append(files, m.Subject.Path)
				}
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"folders": plex.Folders(libs, files), "scanned": len(files)})
}

// beqKodiTest checks a Kodi address from the settings form (before saving): reachable, and what it's playing
func beqKodiTest(c *gin.Context) {
	var b struct {
		Address  string `json:"address"`
		Port     string `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&b); err != nil {
		fail(c, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(b.Address) == "" {
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": "No address: GoWatchIt will use the Plex player's address. Enter Kodi's address to test it."})
		return
	}
	if b.Password == "" {
		b.Password = config.GetEZBeqConfig().KodiPassword // the form doesn't send back a saved password
	}
	kc := kodi.NewClientWith(b.Address, b.User, b.Password, b.Port, 4*time.Second)
	p, err := kc.NowPlaying(c.Request.Context())
	switch {
	case errors.Is(err, kodi.ErrNothingPlaying):
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "Kodi answered at " + kc.URL + " (nothing playing right now)."})
	case err != nil:
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": "No answer from " + kc.URL + ": " + err.Error() +
			". Check Kodi's Settings > Services > Control: \"Allow remote control via HTTP\" on, and the port."})
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": fmt.Sprintf("Kodi answered at %s, playing audio track %d of %d.", kc.URL, p.Current.Index+1, len(p.Streams))})
	}
}
