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
	_ = s.Undecide("e1", "")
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

func TestTitleScopedBlocksAndQueueTidying(t *testing.T) {
	s := newStore(t)
	// Lethal Weapon: the plain file is offered mikejl's Directors Cut BEQ; blocking it is for that file only
	plain := QueueItem{EntryID: "lw", Digest: "d", TitleKey: "plex:plain", Title: "Lethal Weapon", Kind: string(beq.HoldCutForPlain)}
	_, _ = s.Enqueue(plain)
	if err := s.SetItemStatus("lw", "d", "plex:plain", "blocked"); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Decisions("plex:plain", nil)
	if d.TitleBlocks["lw"] != "d" {
		t.Fatalf("title block missing: %+v", d.TitleBlocks)
	}
	d, _ = s.Decisions("plex:dc", nil)
	if _, ok := d.TitleBlocks["lw"]; ok {
		t.Fatal("the block leaked to the Director's Cut file")
	}
	if _, ok := d.ByEntry["lw"]; ok {
		t.Fatal("a title block must not be a global decision")
	}

	// held again after being approved: back to waiting, reported as new
	w := QueueItem{EntryID: "w", Digest: "d", TitleKey: "plex:9", Title: "Home Alone", Kind: "warning"}
	_, _ = s.Enqueue(w)
	_ = s.SetItemStatus("w", "d", "plex:9", "approved")
	if isNew, _ := s.Enqueue(w); !isNew {
		t.Fatal("re-held item should count as new")
	}
	if it, _ := s.QueueItemFor("w", "d", "plex:9"); it.Status != "pending" {
		t.Fatalf("re-held status %s", it.Status)
	}

	// no longer held: waiting items of the title are resolved, except the one still held
	_, _ = s.Enqueue(QueueItem{EntryID: "x", Digest: "d", TitleKey: "plex:9", Kind: "ai"})
	_ = s.ResolveTitle("plex:9", "x", "d")
	if it, _ := s.QueueItemFor("w", "d", "plex:9"); it.Status != "resolved" {
		t.Fatalf("stale item %s", it.Status)
	}
	if it, _ := s.QueueItemFor("x", "d", "plex:9"); it.Status != "pending" {
		t.Fatalf("held item %s", it.Status)
	}
	// approved/blocked items keep their status
	if it, _ := s.QueueItemFor("lw", "d", "plex:plain"); it.Status != "blocked" {
		t.Fatal("blocked item changed")
	}
}

// the same held BEQ queued again under a new ezBEQ ID keeps the decision already made, and old duplicates merge
func TestQueueFollowsDigest(t *testing.T) {
	s := newStore(t)
	_, _ = s.Enqueue(QueueItem{EntryID: "old_7851", Digest: "sb", TitleKey: "plex:94754", Kind: "blank_edition", Label: "mobe1969 · Atmos"})
	if err := s.SetItemStatus("old_7851", "sb", "plex:94754", "blocked"); err != nil {
		t.Fatal(err)
	}
	// the selection no longer holds it (the block follows the digest), so a re-enqueue only happens when it is
	// asked again; either way there is one row, under the new ID
	_, _ = s.Enqueue(QueueItem{EntryID: "new_7851", Digest: "sb", TitleKey: "plex:94754", Kind: "blank_edition", Label: "mobe1969 · Atmos"})
	all, _ := s.Queue("")
	n := 0
	for _, it := range all {
		if it.Digest == "sb" {
			n++
			if it.EntryID != "new_7851" {
				t.Fatalf("row kept the old ID: %+v", it)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d rows for one BEQ, want 1", n)
	}

	// rows saved twice before this fix: merged on start, the decision kept
	_, _ = s.db.Exec(`INSERT INTO beq_queue(entry_id,digest,title_key,status,created_at,last_seen,kind,label) VALUES
		('a_1','dd','plex:1','blocked',1,1,'special','aron7awol · DTS-HD MA 5.1'),('b_1','dd','plex:1','pending',2,2,'special','aron7awol · DTS-HD MA 5.1')`)
	if err := s.keyByDigest(); err != nil {
		t.Fatal(err)
	}
	all, _ = s.Queue("")
	n = 0
	for _, it := range all {
		if it.Digest == "dd" {
			n++
			if it.EntryID != "b_1" || it.Status != "blocked" {
				t.Fatalf("merge kept %+v", it)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d rows after merge, want 1", n)
	}

	// a decision moves with the digest
	_ = s.Decide(beq.Entry{ID: "old_9", Digest: "z"}, false, "kaelaria · Atmos")
	_ = s.Decide(beq.Entry{ID: "new_9", Digest: "z"}, true, "kaelaria · Atmos")
	_ = s.Decide(beq.Entry{ID: "dts_9", Digest: "z"}, false, "kaelaria · DTS-HD MA 7.1") // same file, other track: its own
	d, _ := s.Decisions("", nil)
	if _, ok := d.ByEntry["old_9"]; ok || !d.ByEntry["new_9"].Approved || d.ByEntry["dts_9"].Approved {
		t.Fatalf("decisions: %+v", d.ByEntry)
	}
}
