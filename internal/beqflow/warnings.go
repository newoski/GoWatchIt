package beqflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
)

// ezBEQ drops the first and last character of every author warning when it imports the catalogue ("UHD ONLY - DO
// NOT USE ON BLU-RAY" comes back as "HD ONLY - DO NOT USE ON BLU-RA", "+3MV" as "3M"). The damaged text can't be
// repaired from itself, so GoWatchIt reads the warnings from the catalogue that ezBEQ downloads, and uses them in
// place of ezBEQ's. They are kept with the data, so a restart without internet still has them.

// CatalogueURL is the BEQ catalogue ezBEQ loads
var CatalogueURL = "https://raw.githubusercontent.com/3ll3d00d/beqcatalogue/master/docs/database.json"

const (
	warningsMetaKey = "catalogue_warnings"
	warningsMaxAge  = 12 * time.Hour
)

var (
	warnMu      sync.RWMutex
	warnByDig   map[string][]string // digest -> the author's warnings, as written
	warnFetched time.Time
)

// catalogueWarnings parses the catalogue a record at a time (it is about 40 MB)
func catalogueWarnings(r io.Reader) (map[string][]string, error) {
	dec := json.NewDecoder(r)
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return nil, fmt.Errorf("catalogue: not a list (%v)", err)
	}
	out := map[string][]string{}
	for dec.More() {
		var e struct {
			Digest  string       `json:"digest"`
			Warning beq.FlexList `json:"warning"`
		}
		if err := dec.Decode(&e); err != nil {
			return nil, fmt.Errorf("catalogue: %w", err)
		}
		ws := []string{}
		for _, w := range e.Warning {
			if w = strings.TrimSpace(w); w != "" {
				ws = append(ws, w)
			}
		}
		if e.Digest != "" {
			out[e.Digest] = ws // an empty list too: the author's entry has no warning
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("catalogue: no entries")
	}
	return out, nil
}

// fixWarnings puts the catalogue's warnings on entries from ezBEQ (unchanged when the catalogue isn't loaded or
// doesn't know the entry yet)
func fixWarnings(entries []beq.Entry) []beq.Entry {
	warnMu.RLock()
	defer warnMu.RUnlock()
	if len(warnByDig) == 0 {
		return entries
	}
	for i := range entries {
		if ws, ok := warnByDig[entries[i].Digest]; ok {
			entries[i].Warnings = append(beq.FlexList(nil), ws...)
		}
	}
	return entries
}

// LoadCatalogueWarnings uses the saved warnings at once, then fetches the catalogue when they are older than 12
// hours, and again every 12 hours while GoWatchIt runs
func LoadCatalogueWarnings(ctx context.Context, st *beqstore.Store) {
	log := logger.GetLogger()
	if st != nil {
		var saved struct {
			At   int64               `json:"at"`
			Warn map[string][]string `json:"warn"`
		}
		if raw := st.Meta(warningsMetaKey); raw != "" && json.Unmarshal([]byte(raw), &saved) == nil && len(saved.Warn) > 0 {
			warnMu.Lock()
			warnByDig, warnFetched = saved.Warn, time.Unix(saved.At, 0)
			warnMu.Unlock()
		}
	}
	for {
		warnMu.RLock()
		age := time.Since(warnFetched)
		warnMu.RUnlock()
		if age >= warningsMaxAge {
			if err := refreshWarnings(ctx, st); err != nil {
				log.Warn("BEQ catalogue warnings not refreshed: ezBEQ's (cut short) are used for BEQs not seen yet", slog.Any("error", err))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

func refreshWarnings(ctx context.Context, st *beqstore.Store) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CatalogueURL, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("catalogue: HTTP %d", res.StatusCode)
	}
	all, err := catalogueWarnings(res.Body)
	if err != nil {
		return err
	}
	// only entries with a warning are worth keeping: the rest are "no warning" either way
	keep := map[string][]string{}
	for dg, ws := range all {
		if len(ws) > 0 {
			keep[dg] = ws
		}
	}
	// and the entries without one, so ezBEQ's leftover of a blank warning ("   ") is cleared too
	for dg, ws := range all {
		if len(ws) == 0 {
			keep[dg] = ws
		}
	}
	now := time.Now()
	warnMu.Lock()
	warnByDig, warnFetched = keep, now
	warnMu.Unlock()
	searchMu.Lock()
	if searchCache != nil {
		searchCache = map[string][]beq.Entry{}
	}
	searchMu.Unlock()
	if st != nil {
		withWarning := map[string][]string{}
		for dg, ws := range keep {
			if len(ws) > 0 {
				withWarning[dg] = ws
			}
		}
		b, _ := json.Marshal(struct {
			At   int64               `json:"at"`
			Warn map[string][]string `json:"warn"`
		}{now.Unix(), withWarning})
		if err := st.SetMeta(warningsMetaKey, string(b)); err != nil {
			return err
		}
	}
	logger.GetLogger().Info("BEQ catalogue warnings loaded", slog.Int("entries", len(keep)))
	return nil
}
