package beqstore

import (
	"database/sql"
	"testing"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	_ "github.com/mattn/go-sqlite3"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	s, err := Init(db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestQueueDecideAndDecisions(t *testing.T) {
	s := newStore(t)
	q := QueueItem{EntryID: "e1", Digest: "d1", TitleKey: "plex:1", Title: "Home Alone", Year: 1990, Kind: "warning", Text: "UHD ONLY"}
	isNew, err := s.Enqueue(q)
	if err != nil || !isNew {
		t.Fatalf("new: %v %v", isNew, err)
	}
	if isNew, _ = s.Enqueue(q); isNew {
		t.Fatal("second enqueue should not be new")
	}
	items, _ := s.Queue("pending")
	if len(items) != 1 {
		t.Fatalf("pending: %d", len(items))
	}
	if err := s.Decide(beq.Entry{ID: "e1", Digest: "d1", Title: "Home Alone"}, true, "mobe1969 · blank"); err != nil {
		t.Fatal(err)
	}
	if items, _ = s.Queue("pending"); len(items) != 0 {
		t.Fatal("still pending after approval")
	}
	d, err := s.Decisions("plex:1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if x := d.ByEntry["e1"]; !x.Approved || x.Digest != "d1" {
		t.Fatalf("decision %+v", x)
	}
	// block replaces approve
	_ = s.Decide(beq.Entry{ID: "e1", Digest: "d1"}, false, "")
	d, _ = s.Decisions("", nil)
	if d.ByEntry["e1"].Approved {
		t.Fatal("block did not replace approval")
	}
	_ = s.Undecide("e1")
	d, _ = s.Decisions("", nil)
	if _, ok := d.ByEntry["e1"]; ok {
		t.Fatal("undecide")
	}
}

func TestFixesAndOverrides(t *testing.T) {
	s := newStore(t)
	id, err := s.AddFix(FixRow{EntryID: "e2", Kind: "relabel", Value: "extended", Enabled: true, Title: "Casino Royale"})
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := s.AddFix(FixRow{EntryID: "e2", Kind: "relabel", Value: "extended", Enabled: true})
	if id2 != id {
		t.Fatal("duplicate fix added")
	}
	_ = s.SetFixEnabled(id, false)
	d, _ := s.Decisions("", nil)
	if len(d.Fixes) != 1 || d.Fixes[0].Enabled || d.Fixes[0].Kind != beq.FixRelabel {
		t.Fatalf("fixes %+v", d.Fixes)
	}
	_ = s.DeleteFix(id)
	if f, _ := s.Fixes(); len(f) != 0 {
		t.Fatal("delete")
	}

	if err := s.SetOverride(OverrideRow{TitleKey: "plex:9", Mode: "pin", EntryID: "e3", Digest: "x"}); err != nil {
		t.Fatal(err)
	}
	o, _ := s.Override("plex:9")
	if o == nil || o.Mode != beq.OverridePin || o.EntryID != "e3" {
		t.Fatalf("override %+v", o)
	}
	_ = s.SetOverride(OverrideRow{TitleKey: "plex:9", Mode: ""})
	if o, _ = s.Override("plex:9"); o != nil {
		t.Fatal("automatic should remove the override")
	}
}

func TestMatches(t *testing.T) {
	s := newStore(t)
	_ = s.SaveMatch("plex:2", "2", "Zodiac", 2007, map[string]string{"status": "Loads"})
	_ = s.SaveMatch("plex:1", "1", "aliens", 1986, map[string]string{"status": "Held"})
	_ = s.SaveMatch("plex:1", "1", "Aliens", 1986, map[string]string{"status": "Loads"})
	rows, err := s.Matches()
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d %v", len(rows), err)
	}
	if string(rows[0]) != `{"status":"Loads"}` {
		t.Fatalf("order/update: %s", rows[0])
	}
	if TitleKey("12", "", "", 0) != "plex:12" || TitleKey("", "550", "", 0) != "tmdb:550" {
		t.Fatal("title key")
	}
}
