package beqflow

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/internal/plex"
	"github.com/iloveicedgreentea/go-plex/models"
)

// ScanStatus of the "Scan whole library" job
type ScanStatus struct {
	Running  bool           `json:"running"`
	Done     int            `json:"done"`
	Total    int            `json:"total"`
	Started  int64          `json:"started"`
	Finished int64          `json:"finished"`
	Error    string         `json:"error"`
	Counts   map[string]int `json:"counts"`
	NewHolds int            `json:"newHolds"`
	Removed  int            `json:"removed"` // saved titles Plex no longer has (deleted, or re-added under a new ID)
	// the daily scan: when it runs next (unix seconds, 0 = off), and whether it is due but waiting for playback to stop
	NextAuto    int64 `json:"nextAuto"`
	AutoWaiting bool  `json:"autoWaiting"`
}

var (
	scanMu sync.Mutex
	scan   ScanStatus
)

// ScanState returns the current or last scan's status
func ScanState() ScanStatus {
	scanMu.Lock()
	s := scan
	s.Counts = map[string]int{}
	for k, v := range scan.Counts {
		s.Counts[k] = v
	}
	scanMu.Unlock()
	// after scanMu is released: the daily scan's tick holds autoMu while it takes scanMu (StartScan)
	s.NextAuto, s.AutoWaiting = AutoScanState()
	return s
}

// ErrScanRunning when a scan is already running
var ErrScanRunning = errors.New("a scan is already running")

func plexClient() (*plex.PlexClient, error) {
	if !config.IsPlexEnabled() {
		return nil, errors.New("plex is not enabled in the settings")
	}
	return plex.NewClient(config.GetPlexScheme(), config.GetPlexUrl(), config.GetPlexPort())
}

// StartScan runs the rules on every movie (and, with TV BEQ on, every episode) in the chosen Plex libraries in the background. Nothing is played: each title is checked
// with the track Plex has stored for it. Matches go to the "Current matches" page and holds to the review queue.
func StartScan() error {
	scanMu.Lock()
	if scan.Running {
		scanMu.Unlock()
		return ErrScanRunning
	}
	scan = ScanStatus{Running: true, Started: time.Now().Unix(), Counts: map[string]int{}}
	scanMu.Unlock()

	go func() {
		err := runScan(context.Background())
		scanMu.Lock()
		scan.Running = false
		scan.Finished = time.Now().Unix()
		if err != nil {
			scan.Error = err.Error()
		}
		scanMu.Unlock()
	}()
	return nil
}

func runScan(ctx context.Context) error {
	log := logger.GetLogger()
	cfg := config.GetEZBeqConfig()
	pc, err := plexClient()
	if err != nil {
		return err
	}
	bc, err := ezbeq.NewClient()
	if err != nil {
		return err
	}
	items, err := pc.LibraryItems(ctx, "movie", cfg.ScanMovieLibraries)
	if err != nil {
		return err
	}
	if cfg.EnableTVBEQ {
		eps, err := pc.LibraryItems(ctx, "episode", cfg.ScanTVLibraries)
		if err != nil {
			return err
		}
		items = append(items, eps...)
	}
	scanMu.Lock()
	scan.Total = len(items)
	scanMu.Unlock()
	st := beqstore.Get()
	searchMu.Lock()
	searchCache = map[string][]beq.Entry{}
	searchMu.Unlock()
	defer func() {
		searchMu.Lock()
		searchCache = nil
		searchMu.Unlock()
	}()
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		seen[it.RatingKey] = true
		v, err := checkOne(ctx, pc, bc, st, cfg, it.RatingKey, "scan")
		scanMu.Lock()
		scan.Done++
		if err != nil {
			scan.Counts["error"]++
		} else {
			scan.Counts[string(v.Status)]++
		}
		scanMu.Unlock()
		if err != nil {
			log.Warn("BEQ scan", slog.String("title", it.Title), slog.Any("error", err))
		}
	}
	removed := pruneGone(ctx, pc, st, seen)
	scanMu.Lock()
	scan.Removed = removed
	scanMu.Unlock()
	forgetOwned()
	log.Info("BEQ library scan finished", slog.Int("titles", len(items)), slog.Int("removed", removed))
	return nil
}

// pruneGone removes saved matches of titles Plex no longer has: anything the scan didn't see that Plex answers
// "not found" for (a title in a library the scan doesn't cover is still found, and kept). Their waiting review
// items are closed too. Returns how many were removed.
func pruneGone(ctx context.Context, pc *plex.PlexClient, st *beqstore.Store, seen map[string]bool) int {
	log := logger.GetLogger()
	raws, err := st.Matches()
	if err != nil {
		return 0
	}
	n := 0
	for _, raw := range raws {
		if ctx.Err() != nil {
			break
		}
		var m struct {
			Subject struct {
				TitleKey  string `json:"titleKey"`
				RatingKey string `json:"ratingKey"`
				Title     string `json:"title"`
			} `json:"subject"`
		}
		if json.Unmarshal(raw, &m) != nil || m.Subject.RatingKey == "" || seen[m.Subject.RatingKey] {
			continue
		}
		if _, err := pc.MediaData(ctx, m.Subject.RatingKey); !errors.Is(err, plex.ErrNotFound) {
			continue // still in Plex (or Plex didn't answer: keep it)
		}
		if err := st.DeleteMatch(m.Subject.TitleKey); err != nil {
			log.Warn("removing a title gone from Plex", slog.Any("error", err))
			continue
		}
		_ = st.ResolveTitle(m.Subject.TitleKey, "", "")
		log.Info("Removed a title no longer in Plex", slog.String("title", m.Subject.Title), slog.String("rating_key", m.Subject.RatingKey))
		n++
	}
	return n
}

// checkOne evaluates one Plex item (no playback, Plex's stored track) and records the result
func checkOne(ctx context.Context, pc *plex.PlexClient, bc *ezbeq.BeqClient, st *beqstore.Store, cfg models.EZBEQConfig, ratingKey, source string) (MatchView, error) {
	mc, year, err := pc.MediaDataYear(ctx, ratingKey)
	if err != nil {
		return MatchView{}, err
	}
	s := Describe(ctx, pc, &mc, cfg, "", false)
	if year > 0 && s.Kind != KindEpisode {
		s.Year = year // Plex's year beats one read from the file name
	}
	if skip, why := skipped(s, &mc, cfg); skip {
		v := MatchView{Subject: s, Status: beq.StatusNever, Why: "No BEQ: " + why, CheckedAt: time.Now().Unix(), Source: source}
		record(st, v)
		return v, nil
	}
	v, err := Evaluate(bc, st, cfg, s)
	v.Source = source
	if isNew := record(st, v); isNew {
		scanMu.Lock()
		scan.NewHolds++
		scanMu.Unlock()
	}
	if errors.Is(err, ErrNoTMDB) {
		return v, nil // shown on the page as "No match" with the reason
	}
	return v, err
}

// Recheck re-runs the rules for one title (after an approval, a fix or an override) and returns the new match
func Recheck(ctx context.Context, ratingKey string) (MatchView, error) {
	if strings.TrimSpace(ratingKey) == "" {
		return MatchView{}, errors.New("no Plex rating key for this title")
	}
	pc, err := plexClient()
	if err != nil {
		return MatchView{}, err
	}
	bc, err := ezbeq.NewClient()
	if err != nil {
		return MatchView{}, err
	}
	return checkOne(ctx, pc, bc, beqstore.Get(), config.GetEZBeqConfig(), ratingKey, "recheck")
}
