// Package beqstore keeps the user's BEQ decisions and the latest matches in the GoWatchIt database:
// approvals and blocks, the review queue, manual fixes, per-title overrides, and the "Current matches" list.
package beqstore

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
)

// Store wraps the database
type Store struct {
	db *sql.DB
	mu sync.Mutex
}

var (
	global   *Store
	globalMu sync.RWMutex
)

// Init creates the tables and sets the global store
func Init(db *sql.DB) (*Store, error) {
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	globalMu.Lock()
	global = s
	globalMu.Unlock()
	return s, nil
}

// Get returns the global store, or nil before Init
func Get() *Store {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return global
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS beq_decisions (
			entry_id TEXT PRIMARY KEY, digest TEXT NOT NULL, approved INTEGER NOT NULL,
			title TEXT, label TEXT, updated_at INTEGER)`,
		`CREATE TABLE IF NOT EXISTS beq_queue (
			entry_id TEXT NOT NULL, digest TEXT NOT NULL, title_key TEXT NOT NULL,
			title TEXT, year INTEGER, label TEXT, kind TEXT, category TEXT, text TEXT, relabel_to TEXT,
			ties TEXT, status TEXT NOT NULL DEFAULT 'pending', created_at INTEGER, last_seen INTEGER,
			PRIMARY KEY (entry_id, digest, title_key))`,
		`CREATE TABLE IF NOT EXISTS beq_fixes (
			id INTEGER PRIMARY KEY AUTOINCREMENT, entry_id TEXT NOT NULL, kind TEXT NOT NULL, value TEXT,
			enabled INTEGER NOT NULL DEFAULT 1, title TEXT, label TEXT, note TEXT, created_at INTEGER)`,
		`CREATE TABLE IF NOT EXISTS beq_overrides (
			title_key TEXT PRIMARY KEY, mode TEXT NOT NULL, entry_id TEXT, digest TEXT, title TEXT, label TEXT,
			updated_at INTEGER)`,
		`CREATE TABLE IF NOT EXISTS beq_matches (
			title_key TEXT PRIMARY KEY, rating_key TEXT, title TEXT, year INTEGER, data TEXT, scanned_at INTEGER)`,
		`CREATE TABLE IF NOT EXISTS beq_meta (key TEXT PRIMARY KEY, value TEXT)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("beqstore: %w", err)
		}
	}
	// columns added later (an existing database gets them; "duplicate column" means it already has them)
	for _, q := range []string{
		`ALTER TABLE beq_overrides ADD COLUMN entry_title TEXT`,
		`ALTER TABLE beq_overrides ADD COLUMN note TEXT`,
		`ALTER TABLE beq_fixes ADD COLUMN digest TEXT`,
	} {
		if _, err := s.db.Exec(q); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("beqstore: %w", err)
		}
	}
	if err := s.keyByDigest(); err != nil {
		return fmt.Errorf("beqstore: %w", err)
	}
	return nil
}

func now() int64 { return time.Now().Unix() }

// keyByDigest tidies records saved before ezBEQ entry IDs were known to change with every catalogue update:
// fixes get the digest of the version they were made for, and a held BEQ queued again under a new ID is merged
// with its earlier row, keeping the decision already made (approved or blocked) over a newer "pending".
func (s *Store) keyByDigest() error {
	for _, q := range []string{
		`UPDATE beq_fixes SET digest=(SELECT digest FROM beq_queue q WHERE q.entry_id=beq_fixes.entry_id ORDER BY last_seen DESC LIMIT 1)
			WHERE COALESCE(digest,'')=''`,
		`UPDATE beq_fixes SET digest=(SELECT digest FROM beq_decisions d WHERE d.entry_id=beq_fixes.entry_id)
			WHERE COALESCE(digest,'')=''`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	rows, err := s.db.Query(`SELECT entry_id,digest,title_key,status,COALESCE(last_seen,0),label FROM beq_queue
		WHERE COALESCE(label,'')<>'' AND (digest,title_key,label) IN
			(SELECT digest,title_key,label FROM beq_queue GROUP BY digest,title_key,label HAVING COUNT(*)>1)
		ORDER BY digest,title_key,label,last_seen DESC`)
	if err != nil {
		return err
	}
	type row struct {
		id, dg, tk, status, label string
		seen                      int64
	}
	groups := map[string][]row{}
	order := []string{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.dg, &r.tk, &r.status, &r.seen, &r.label); err != nil {
			rows.Close()
			return err
		}
		k := r.dg + "\x00" + r.tk + "\x00" + r.label
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	rows.Close()
	for _, k := range order {
		g := groups[k] // newest first
		keep, status := g[0], g[0].status
		if status != "approved" && status != "blocked" {
			for _, r := range g[1:] {
				if r.status == "approved" || r.status == "blocked" {
					status = r.status
					break
				}
			}
		}
		for _, r := range g[1:] {
			if _, err := s.db.Exec(`DELETE FROM beq_queue WHERE entry_id=? AND digest=? AND title_key=?`, r.id, r.dg, r.tk); err != nil {
				return err
			}
		}
		if _, err := s.db.Exec(`UPDATE beq_queue SET status=? WHERE entry_id=? AND digest=? AND title_key=?`, status, keep.id, keep.dg, keep.tk); err != nil {
			return err
		}
	}
	return nil
}

// ---- small settings kept with the data (e.g. which label format saved records use) ----

// Meta returns a stored value, "" when unset
func (s *Store) Meta(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT COALESCE(value,'') FROM beq_meta WHERE key=?`, key).Scan(&v)
	return v
}

// SetMeta stores a value
func (s *Store) SetMeta(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`INSERT INTO beq_meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// SetQueueText updates a queue item's title, BEQ label and reason (wording only; status and dates unchanged)
func (s *Store) SetQueueText(entryID, digest, titleKey, title, label, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE beq_queue SET title=?, label=?, text=? WHERE entry_id=? AND digest=? AND title_key=?`,
		title, label, text, entryID, digest, titleKey)
	return err
}

// ReplaceInLabels rewrites part of the saved BEQ labels of decisions, fixes, overrides and the queue
func (s *Store) ReplaceInLabels(old, repl string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range []string{"beq_decisions", "beq_fixes", "beq_overrides", "beq_queue"} {
		if _, err := s.db.Exec(`UPDATE `+t+` SET label=REPLACE(label,?,?) WHERE label LIKE ?`, old, repl, "%"+old+"%"); err != nil {
			return err
		}
	}
	return nil
}

// ---- decisions ----

// Decide records an approval (approved=true) or a block for one version (digest) of an entry
func (s *Store) Decide(e beq.Entry, approved bool, label string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// one decision per BEQ version, whatever ID ezBEQ gave it at the time
	// (same digest and same label: one author's filter file can be listed under several tracks, each its own entry)
	if _, err := s.db.Exec(`DELETE FROM beq_decisions WHERE digest=? AND entry_id<>? AND COALESCE(label,'')=? AND ?<>''`, e.Digest, e.ID, label, label); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO beq_decisions(entry_id,digest,approved,title,label,updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(entry_id) DO UPDATE SET digest=excluded.digest, approved=excluded.approved,
		title=excluded.title, label=excluded.label, updated_at=excluded.updated_at`,
		e.ID, e.Digest, boolInt(approved), e.Title, label, now())
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE beq_queue SET status=? WHERE digest=? AND (entry_id=? OR (COALESCE(label,'')=? AND ?<>''))`,
		statusFor(approved), e.Digest, e.ID, label, label)
	return err
}

func statusFor(approved bool) string {
	if approved {
		return "approved"
	}
	return "blocked"
}

// Undecide removes an approval or block
// (digest "" = by ID only; otherwise also the same BEQ version saved under an older ID)
func (s *Store) Undecide(entryID, digest string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`DELETE FROM beq_decisions WHERE entry_id=? OR (?<>'' AND digest=?)`, entryID, digest, digest); err != nil {
		return err
	}
	_, err := s.db.Exec(`UPDATE beq_queue SET status='pending' WHERE entry_id=? OR (?<>'' AND digest=?)`, entryID, digest, digest)
	return err
}

// DecisionRow for listings
type DecisionRow struct {
	EntryID   string `json:"entryId"`
	Digest    string `json:"digest"`
	Approved  bool   `json:"approved"`
	Title     string `json:"title"`
	Label     string `json:"label"`
	UpdatedAt int64  `json:"updatedAt"`
}

// Decisions lists all approvals and blocks
func (s *Store) DecisionRows() ([]DecisionRow, error) {
	rows, err := s.db.Query(`SELECT entry_id,digest,approved,COALESCE(title,''),COALESCE(label,''),COALESCE(updated_at,0)
		FROM beq_decisions ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DecisionRow{}
	for rows.Next() {
		var r DecisionRow
		var a int
		if err := rows.Scan(&r.EntryID, &r.Digest, &a, &r.Title, &r.Label, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Approved = a == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- fixes ----

// FixRow is a stored fix
type FixRow struct {
	ID      int64  `json:"id"`
	EntryID string `json:"entryId"`
	Digest  string `json:"digest,omitempty"`
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Title   string `json:"title"`
	Label   string `json:"label"`
	Note    string `json:"note"`
}

// AddFix stores a fix; an identical one (same entry, kind, value) is re-enabled instead of duplicated
func (s *Store) AddFix(f FixRow) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var id int64
	err := s.db.QueryRow(`SELECT id FROM beq_fixes WHERE entry_id=? AND kind=? AND COALESCE(value,'')=?`,
		f.EntryID, f.Kind, f.Value).Scan(&id)
	if err == nil {
		_, err = s.db.Exec(`UPDATE beq_fixes SET enabled=?, note=COALESCE(NULLIF(?,''),note) WHERE id=?`, boolInt(f.Enabled), f.Note, id)
		return id, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if f.Digest == "" { // the version it is for, from what GoWatchIt has seen of the entry
		_ = s.db.QueryRow(`SELECT digest FROM beq_queue WHERE entry_id=? ORDER BY last_seen DESC LIMIT 1`, f.EntryID).Scan(&f.Digest)
	}
	if f.Digest == "" {
		_ = s.db.QueryRow(`SELECT digest FROM beq_decisions WHERE entry_id=?`, f.EntryID).Scan(&f.Digest)
	}
	res, err := s.db.Exec(`INSERT INTO beq_fixes(entry_id,kind,value,enabled,title,label,note,created_at,digest) VALUES(?,?,?,?,?,?,?,?,?)`,
		f.EntryID, f.Kind, f.Value, boolInt(f.Enabled), f.Title, f.Label, f.Note, now(), f.Digest)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SetFixEnabled switches a fix on or off
func (s *Store) SetFixEnabled(id int64, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE beq_fixes SET enabled=? WHERE id=?`, boolInt(enabled), id)
	return err
}

// DeleteFix removes a fix
func (s *Store) DeleteFix(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM beq_fixes WHERE id=?`, id)
	return err
}

// Fixes lists all fixes
func (s *Store) Fixes() ([]FixRow, error) {
	rows, err := s.db.Query(`SELECT id,entry_id,kind,COALESCE(value,''),enabled,COALESCE(title,''),COALESCE(label,''),COALESCE(note,''),COALESCE(digest,'')
		FROM beq_fixes ORDER BY title, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FixRow{}
	for rows.Next() {
		var f FixRow
		var en int
		if err := rows.Scan(&f.ID, &f.EntryID, &f.Kind, &f.Value, &en, &f.Title, &f.Label, &f.Note, &f.Digest); err != nil {
			return nil, err
		}
		f.Enabled = en == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---- overrides ----

// OverrideRow is a stored per-title override
type OverrideRow struct {
	TitleKey string `json:"titleKey"`
	Mode     string `json:"mode"`
	EntryID  string `json:"entryId"`
	Digest   string `json:"digest"`
	Title    string `json:"title"`
	Label    string `json:"label"`
	// EntryTitle: the pinned BEQ's catalogue title (see beq.Override)
	EntryTitle string `json:"entryTitle"`
	// Note: the user's own note on the Manual Overrides page (kept when the override changes)
	Note      string `json:"note"`
	UpdatedAt int64  `json:"updatedAt"`
}

// SetOverride stores an override; mode "" (automatic) removes it
func (s *Store) SetOverride(o OverrideRow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.Mode == "" {
		_, err := s.db.Exec(`DELETE FROM beq_overrides WHERE title_key=?`, o.TitleKey)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO beq_overrides(title_key,mode,entry_id,digest,title,label,entry_title,note,updated_at) VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(title_key) DO UPDATE SET mode=excluded.mode, entry_id=excluded.entry_id, digest=excluded.digest,
		title=excluded.title, label=excluded.label, entry_title=excluded.entry_title,
		note=COALESCE(NULLIF(excluded.note,''), beq_overrides.note), updated_at=excluded.updated_at`,
		o.TitleKey, o.Mode, o.EntryID, o.Digest, o.Title, o.Label, o.EntryTitle, o.Note, now())
	return err
}

// SetOverrideNote sets (or clears) the note on a title's override
func (s *Store) SetOverrideNote(titleKey, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`UPDATE beq_overrides SET note=? WHERE title_key=?`, strings.TrimSpace(note), titleKey)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("no Manual Override for this title")
	}
	return nil
}

// Overrides lists every stored override (Manual Override and Disable BEQ), by title
func (s *Store) Overrides() ([]OverrideRow, error) {
	rows, err := s.db.Query(`SELECT title_key,mode,COALESCE(entry_id,''),COALESCE(digest,''),COALESCE(title,''),COALESCE(label,''),
		COALESCE(entry_title,''),COALESCE(note,''),COALESCE(updated_at,0) FROM beq_overrides ORDER BY title COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OverrideRow{}
	for rows.Next() {
		var o OverrideRow
		if err := rows.Scan(&o.TitleKey, &o.Mode, &o.EntryID, &o.Digest, &o.Title, &o.Label, &o.EntryTitle, &o.Note, &o.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Override returns the override for a title, if any
func (s *Store) Override(titleKey string) (*beq.Override, error) {
	var mode, id, digest, entryTitle string
	err := s.db.QueryRow(`SELECT mode,COALESCE(entry_id,''),COALESCE(digest,''),COALESCE(entry_title,'') FROM beq_overrides WHERE title_key=?`, titleKey).
		Scan(&mode, &id, &digest, &entryTitle)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &beq.Override{Mode: beq.OverrideMode(mode), EntryID: id, Digest: digest, EntryTitle: entryTitle}, nil
}

// ---- decisions for a selection ----

// Decisions loads everything the rules need for one title
func (s *Store) Decisions(titleKey string, threadCuts map[string][]string) (*beq.Decisions, error) {
	d := &beq.Decisions{ByEntry: map[string]beq.Decision{}, ThreadCuts: threadCuts}
	rows, err := s.db.Query(`SELECT entry_id,digest,approved FROM beq_decisions`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, dg string
		var a int
		if err := rows.Scan(&id, &dg, &a); err != nil {
			rows.Close()
			return nil, err
		}
		d.ByEntry[id] = beq.Decision{Approved: a == 1, Digest: dg}
	}
	rows.Close()
	fixes, err := s.Fixes()
	if err != nil {
		return nil, err
	}
	for _, f := range fixes {
		d.Fixes = append(d.Fixes, beq.Fix{EntryID: f.EntryID, Digest: f.Digest, Kind: beq.FixKind(f.Kind), Value: f.Value, Enabled: f.Enabled})
	}
	if titleKey != "" {
		if d.Override, err = s.Override(titleKey); err != nil {
			return nil, err
		}
		d.TitleBlocks = map[string]string{}
		rows, err := s.db.Query(`SELECT entry_id,digest||char(0)||kind FROM beq_queue WHERE title_key=? AND status='blocked' AND kind IN (?,?,?)`,
			titleKey, string(beq.HoldBlankEdition), string(beq.HoldCutForPlain), string(beq.HoldSpecial))
		if err != nil {
			return nil, err
		}
		d.TitleBlockedKinds = map[beq.HoldKind]bool{}
		for rows.Next() {
			var id, dg string
			if err := rows.Scan(&id, &dg); err != nil {
				rows.Close()
				return nil, err
			}
			dg, kind, _ := strings.Cut(dg, "\x00")
			d.TitleBlocks[id] = dg
			d.TitleBlockedKinds[beq.HoldKind(kind)] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return d, nil
}

// TitleScoped reports whether a hold kind is about one file (its cut), so approving or blocking it applies to
// that title only
func TitleScoped(kind string) bool {
	return kind == string(beq.HoldBlankEdition) || kind == string(beq.HoldCutForPlain) || kind == string(beq.HoldSpecial)
}

// SetItemStatus sets the status of one queue item (one entry version for one title)
func (s *Store) SetItemStatus(entryID, digest, titleKey, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE beq_queue SET status=? WHERE entry_id=? AND digest=? AND title_key=?`, status, entryID, digest, titleKey)
	return err
}

// ResolveTitle marks a title's waiting items as no longer needed, except the one still held (keepEntry, "" for
// none): after a fix, an approval or a settings change the title may not be held any more
func (s *Store) ResolveTitle(titleKey, keepEntry, keepDigest string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE beq_queue SET status='resolved' WHERE title_key=? AND status='pending' AND NOT (entry_id=? AND digest=?)`,
		titleKey, keepEntry, keepDigest)
	return err
}

// DeleteFixFor removes the fixes of one kind and value for an entry (undoing an approval that added one)
func (s *Store) DeleteFixFor(entryID, kind, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM beq_fixes WHERE entry_id=? AND kind=? AND COALESCE(value,'')=?`, entryID, kind, value)
	return err
}

// ---- review queue ----

// QueueItem is a held BEQ waiting for review
type QueueItem struct {
	EntryID   string      `json:"entryId"`
	Digest    string      `json:"digest"`
	TitleKey  string      `json:"titleKey"`
	Title     string      `json:"title"`
	Year      int         `json:"year"`
	Label     string      `json:"label"`
	Kind      string      `json:"kind"`
	Category  string      `json:"category"`
	Text      string      `json:"text"`
	RelabelTo string      `json:"relabelTo"`
	Ties      []beq.Entry `json:"ties,omitempty"`
	Status    string      `json:"status"`
	CreatedAt int64       `json:"createdAt"`
	LastSeen  int64       `json:"lastSeen"`
}

// Enqueue adds (or refreshes) a held BEQ in the queue; it returns true when the item is new
func (s *Store) Enqueue(q QueueItem) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ties, _ := json.Marshal(q.Ties)
	// the same BEQ version queued for this title before under an older ezBEQ ID: carry it to the new ID
	var oldID string
	_ = s.db.QueryRow(`SELECT entry_id FROM beq_queue WHERE digest=? AND title_key=? AND entry_id<>? AND COALESCE(label,'')=? AND ?<>''
		ORDER BY last_seen DESC LIMIT 1`, q.Digest, q.TitleKey, q.EntryID, q.Label, q.Label).Scan(&oldID)
	if oldID != "" {
		var have int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM beq_queue WHERE entry_id=? AND digest=? AND title_key=?`, q.EntryID, q.Digest, q.TitleKey).Scan(&have)
		if have == 0 {
			if _, err := s.db.Exec(`UPDATE beq_queue SET entry_id=? WHERE entry_id=? AND digest=? AND title_key=?`, q.EntryID, oldID, q.Digest, q.TitleKey); err != nil {
				return false, err
			}
		}
		if _, err := s.db.Exec(`DELETE FROM beq_queue WHERE digest=? AND title_key=? AND entry_id<>? AND COALESCE(label,'')=?`, q.Digest, q.TitleKey, q.EntryID, q.Label); err != nil {
			return false, err
		}
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM beq_queue WHERE entry_id=? AND digest=? AND title_key=?`,
		q.EntryID, q.Digest, q.TitleKey).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		// held again: it needs a decision, whatever was decided before (that decision no longer covers it)
		var status string
		_ = s.db.QueryRow(`SELECT status FROM beq_queue WHERE entry_id=? AND digest=? AND title_key=?`, q.EntryID, q.Digest, q.TitleKey).Scan(&status)
		_, err := s.db.Exec(`UPDATE beq_queue SET last_seen=?, text=?, kind=?, category=?, relabel_to=?, ties=?, label=?, title=?, year=?, status='pending'
			WHERE entry_id=? AND digest=? AND title_key=?`, now(), q.Text, q.Kind, q.Category, q.RelabelTo, string(ties), q.Label,
			q.Title, q.Year, q.EntryID, q.Digest, q.TitleKey)
		return err == nil && status != "pending", err
	}
	_, err := s.db.Exec(`INSERT INTO beq_queue(entry_id,digest,title_key,title,year,label,kind,category,text,relabel_to,ties,status,created_at,last_seen)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,'pending',?,?)`,
		q.EntryID, q.Digest, q.TitleKey, q.Title, q.Year, q.Label, q.Kind, q.Category, q.Text, q.RelabelTo, string(ties), now(), now())
	return err == nil, err
}

// Queue lists queue items; status "" lists all
func (s *Store) Queue(status string) ([]QueueItem, error) {
	q := `SELECT entry_id,digest,title_key,COALESCE(title,''),COALESCE(year,0),COALESCE(label,''),COALESCE(kind,''),
		COALESCE(category,''),COALESCE(text,''),COALESCE(relabel_to,''),COALESCE(ties,''),status,COALESCE(created_at,0),COALESCE(last_seen,0)
		FROM beq_queue`
	args := []any{}
	if status != "" {
		q += ` WHERE status=?`
		args = append(args, status)
	}
	q += ` ORDER BY last_seen DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QueueItem{}
	for rows.Next() {
		var it QueueItem
		var ties string
		if err := rows.Scan(&it.EntryID, &it.Digest, &it.TitleKey, &it.Title, &it.Year, &it.Label, &it.Kind, &it.Category,
			&it.Text, &it.RelabelTo, &ties, &it.Status, &it.CreatedAt, &it.LastSeen); err != nil {
			return nil, err
		}
		if ties != "" && ties != "null" {
			_ = json.Unmarshal([]byte(ties), &it.Ties)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// QueueItemFor finds one queue item
func (s *Store) QueueItemFor(entryID, digest, titleKey string) (*QueueItem, error) {
	items, err := s.Queue("")
	if err != nil {
		return nil, err
	}
	for i := range items {
		it := items[i]
		if it.EntryID == entryID && it.Digest == digest && (titleKey == "" || it.TitleKey == titleKey) {
			return &it, nil
		}
	}
	return nil, nil
}

// SetQueueStatus sets the status of queue items for an entry version (all titles)
func (s *Store) SetQueueStatus(entryID, digest, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE beq_queue SET status=? WHERE entry_id=? AND digest=?`, status, entryID, digest)
	return err
}

// ---- current matches ----

// SaveMatch stores the latest match for a title (data is JSON for the page)
func (s *Store) SaveMatch(titleKey, ratingKey, title string, year int, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(`INSERT INTO beq_matches(title_key,rating_key,title,year,data,scanned_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(title_key) DO UPDATE SET rating_key=excluded.rating_key, title=excluded.title, year=excluded.year,
		data=excluded.data, scanned_at=excluded.scanned_at`, titleKey, ratingKey, title, year, string(b), now())
	return err
}

// Matches returns the stored match data, raw JSON per title, sorted by title
func (s *Store) Matches() ([]json.RawMessage, error) {
	rows, err := s.db.Query(`SELECT data FROM beq_matches ORDER BY title COLLATE NOCASE, year`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(d))
	}
	return out, rows.Err()
}

// DeleteMatch removes a title's saved match (a title gone from Plex)
func (s *Store) DeleteMatch(titleKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM beq_matches WHERE title_key=?`, titleKey)
	return err
}

// Match returns the stored match data for one title
func (s *Store) Match(titleKey string) (json.RawMessage, error) {
	var d string
	err := s.db.QueryRow(`SELECT data FROM beq_matches WHERE title_key=?`, titleKey).Scan(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return json.RawMessage(d), err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TitleKey builds the key a title's override and match are stored under: the Plex rating key when known
func TitleKey(ratingKey, tmdb, title string, year int) string {
	if strings.TrimSpace(ratingKey) != "" {
		return "plex:" + strings.TrimSpace(ratingKey)
	}
	if strings.TrimSpace(tmdb) != "" {
		return fmt.Sprintf("tmdb:%s", tmdb)
	}
	return fmt.Sprintf("title:%s|%d", strings.ToLower(strings.TrimSpace(title)), year)
}
