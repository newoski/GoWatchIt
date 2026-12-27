package beqflow

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
)

// The library's films by TMDB id (or title + year when Plex has no TMDB id), with each file's edition, built from
// the saved match records. Rebuilt at most once a minute, so a scan sees the files it has already checked.
type ownedIndex struct {
	mu         sync.Mutex
	built      time.Time
	films      map[string][]ownedFile
	rebuilding bool
}

type ownedFile struct {
	titleKey string
	edition  string
}

var owned ownedIndex

// filmKey groups the files of one film: TMDB id when Plex has it, else title and year
func filmKey(tmdb, title string, year int) string {
	if t := strings.TrimSpace(tmdb); t != "" && t != "0" {
		return "tmdb:" + t
	}
	if strings.TrimSpace(title) == "" {
		return ""
	}
	return "title:" + strings.ToLower(strings.TrimSpace(title)) + ":" + strconv.Itoa(year)
}

// ownedEditions: the editions of the library's other files of the same film (separate Plex items)
func ownedEditions(st *beqstore.Store, s Subject) []string {
	if st == nil || s.Kind != KindMovie {
		return nil
	}
	key := filmKey(s.TMDB, s.Title, s.Year)
	if key == "" {
		return nil
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	switch {
	case owned.films == nil || (scanning() && time.Since(owned.built) > time.Minute):
		owned.films = buildOwned(st)
		owned.built = time.Now()
	case time.Since(owned.built) > time.Minute && !owned.rebuilding:
		// playback: use what's built (a film's editions rarely change) and refresh it in the background
		owned.rebuilding = true
		go func() {
			f := buildOwned(st)
			owned.mu.Lock()
			owned.films, owned.built, owned.rebuilding = f, time.Now(), false
			owned.mu.Unlock()
		}()
	}
	var out []string
	seen := map[string]bool{}
	for _, f := range owned.films[key] {
		if f.titleKey == s.TitleKey || f.edition == "" || seen[strings.ToLower(f.edition)] {
			continue
		}
		seen[strings.ToLower(f.edition)] = true
		out = append(out, f.edition)
	}
	return out
}

func buildOwned(st *beqstore.Store) map[string][]ownedFile {
	films := map[string][]ownedFile{}
	raws, err := st.Matches()
	if err != nil {
		return films
	}
	for _, raw := range raws {
		var m struct {
			Subject struct {
				TitleKey string `json:"titleKey"`
				Title    string `json:"title"`
				Year     int    `json:"year"`
				Kind     string `json:"kind"`
				TMDB     string `json:"tmdb"`
				File     struct {
					Edition string `json:"Edition"`
				} `json:"file"`
			} `json:"subject"`
		}
		if json.Unmarshal(raw, &m) != nil || m.Subject.Kind != KindMovie {
			continue
		}
		key := filmKey(m.Subject.TMDB, m.Subject.Title, m.Subject.Year)
		if key == "" {
			continue
		}
		films[key] = append(films[key], ownedFile{titleKey: m.Subject.TitleKey, edition: strings.TrimSpace(m.Subject.File.Edition)})
	}
	return films
}

// forgetOwned makes the next lookup rebuild the index (tests, and after a library scan)
func forgetOwned() {
	owned.mu.Lock()
	owned.films = nil
	owned.mu.Unlock()
}
