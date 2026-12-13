package beqflow

import (
	"context"
	"testing"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
)

// a saved title Plex no longer has (deleted, or re-added under a new rating key) is removed after a scan, with its
// waiting review items; one Plex still has (in a library the scan doesn't cover) is kept
func TestPruneGone(t *testing.T) {
	px := newFakePlex(t, plexItem{key: "8101", title: "Kept", tmdb: "1", res: "4k", file: "/Movies/Kept (2014).mkv", tracks: []string{atmos}})
	pc := fakePlexClient(t, px)
	st := beqstore.Get()
	e := beq.Entry{ID: "pg-1", Title: "Gone", Author: "aron7awol", AudioTypes: beq.FlexList{"Atmos"}, Digest: "g1"}
	for _, v := range []MatchView{
		{Subject: Subject{TitleKey: "plex:8101", RatingKey: "8101", Title: "Kept", Kind: KindMovie}, Status: beq.StatusLoads},
		{Subject: Subject{TitleKey: "plex:8102", RatingKey: "8102", Title: "Gone", Kind: KindMovie}, Status: beq.StatusHeld,
			Held: &beq.Candidate{Entry: e, Hold: &beq.Hold{Kind: beq.HoldAI, Text: "AI"}}},
		{Subject: Subject{TitleKey: "plex:8103", RatingKey: "8103", Title: "Seen", Kind: KindMovie}, Status: beq.StatusLoads},
	} {
		v.CheckedAt = time.Now().Unix()
		record(st, v)
	}
	if it, _ := st.QueueItemFor("pg-1", "g1", "plex:8102"); it == nil || it.Status != "pending" {
		t.Fatalf("setup: queue item %+v", it)
	}
	// (other tests' titles in the shared store aren't in this fake Plex either, so they go too)
	if n := pruneGone(context.Background(), pc, st, map[string]bool{"8103": true}); n < 1 {
		t.Fatalf("removed %d", n)
	}
	if raw, _ := st.Match("plex:8102"); raw != nil {
		t.Fatal("gone title still saved")
	}
	for _, k := range []string{"plex:8101", "plex:8103"} {
		if raw, _ := st.Match(k); raw == nil {
			t.Fatalf("%s removed", k)
		}
	}
	if it, _ := st.QueueItemFor("pg-1", "g1", "plex:8102"); it == nil || it.Status != "resolved" {
		t.Fatalf("queue item of the gone title: %+v", it)
	}
}
