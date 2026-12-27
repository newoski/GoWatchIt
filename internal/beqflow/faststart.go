package beqflow

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/kodi"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/models"
)

// Fast start: with PlexKodiConnect, Plex's play webhook arrives about 7 s after Kodi starts the film. While nothing
// is playing, GoWatchIt asks Kodi once a second whether something started; when it has, the file is matched to its
// Plex item (plex_id in Kodi's path, or the file name from the library scan) and a play event goes through the
// usual path at once. Plex stays the source for what the title is; the webhook that follows is recognised and
// skipped. A file that can't be matched waits for the webhook, as before.

// fastStartEvery: how often Kodi is asked while nothing plays; fastStartIdle: how often while Kodi doesn't answer
// (no address yet, the Shield asleep, Kodi closed), so a missing Kodi costs nothing
var (
	fastStartEvery = time.Second
	fastStartIdle  = 30 * time.Second
)

// fastStartHold: a Plex play webhook this soon after a fast start of the same title is the same play
const fastStartHold = 2 * time.Minute

var (
	fastMu      sync.Mutex
	fastStarted = map[string]time.Time{} // rating key -> when it was started from Kodi
	lastPlayer  string                   // the Plex player's address from the last webhook (used when Kodi's address is blank)
)

// NotePlayer remembers the address of the Plex player that sent a webhook
func NotePlayer(ip string) {
	if ip = strings.TrimSpace(ip); ip != "" {
		fastMu.Lock()
		lastPlayer = ip
		fastMu.Unlock()
	}
}

func ratingKeyOfKey(key string) string {
	k := strings.TrimRight(strings.TrimSpace(key), "/")
	if i := strings.LastIndex(k, "/"); i >= 0 {
		k = k[i+1:]
	}
	return k
}

// startedFromKodi reports whether rk was started from Kodi's play signal within fastStartHold
func startedFromKodi(rk string) bool {
	fastMu.Lock()
	defer fastMu.Unlock()
	t, ok := fastStarted[rk]
	return ok && time.Since(t) < fastStartHold
}

// takeFastStart: true (once) when rk was just started from Kodi; the entry is used up so a later play event for the
// title (some Plex clients send "play" for a resume) is handled normally
func takeFastStart(rk string) bool {
	fastMu.Lock()
	defer fastMu.Unlock()
	t, ok := fastStarted[rk]
	delete(fastStarted, rk)
	return ok && time.Since(t) < fastStartHold
}

// forgetFastStarts: a pause or stop ends the window in which Plex's play webhook is taken as the same play
func forgetFastStarts() {
	fastMu.Lock()
	fastStarted = map[string]time.Time{}
	fastMu.Unlock()
}

func forgetFastStart(rk string) {
	fastMu.Lock()
	delete(fastStarted, rk)
	fastMu.Unlock()
}

func markFastStart(rk string) {
	fastMu.Lock()
	defer fastMu.Unlock()
	now := time.Now()
	for k, t := range fastStarted {
		if now.Sub(t) > fastStartHold {
			delete(fastStarted, k)
		}
	}
	fastStarted[rk] = now
}

// fileIndex maps a file name (lower case) to the Plex item the library scan recorded for it
type fileItem struct {
	RatingKey string
	Kind      string
	Title     string
	Year      int
	FileName  string
}

type fileIndex struct {
	mu    sync.Mutex
	byKey map[string]fileItem
	items []fileItem // every item, for finding a film by title and year (Kodi clips)
	built time.Time
}

var files fileIndex

// lookup finds the Plex item for a file name, rebuilding the index from the stored matches when it misses (at most
// once a minute)
func (f *fileIndex) lookup(st *beqstore.Store, name string) (fileItem, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := strings.ToLower(name)
	if it, ok := f.byKey[key]; ok {
		return it, true
	}
	if st == nil || time.Since(f.built) < time.Minute {
		return fileItem{}, false
	}
	if !f.rebuild(st) {
		return fileItem{}, false
	}
	it, ok := f.byKey[key]
	return it, ok
}

// rebuild reads the index from the stored matches (the caller holds f.mu)
func (f *fileIndex) rebuild(st *beqstore.Store) bool {
	f.built = time.Now()
	rows, err := st.Matches()
	if err != nil {
		return false
	}
	idx := make(map[string]fileItem, len(rows))
	items := make([]fileItem, 0, len(rows))
	for _, raw := range rows {
		var m struct {
			Subject struct {
				RatingKey string `json:"ratingKey"`
				Kind      string `json:"kind"`
				Title     string `json:"title"`
				Year      int    `json:"year"`
				FileName  string `json:"fileName"`
				Path      string `json:"path"`
			} `json:"subject"`
		}
		if json.Unmarshal(raw, &m) != nil || m.Subject.RatingKey == "" {
			continue
		}
		name := m.Subject.FileName
		if name == "" {
			name = baseName(m.Subject.Path)
		}
		it := fileItem{m.Subject.RatingKey, m.Subject.Kind, m.Subject.Title, m.Subject.Year, name}
		items = append(items, it)
		if name != "" {
			idx[strings.ToLower(name)] = it
		}
	}
	f.byKey, f.items = idx, items
	return true
}

// kodiFileName: the file name of what Kodi plays ("" for streams and add-on paths without a file)
func kodiFileName(file string) string {
	k := strings.TrimSpace(file)
	// only URLs (plugin://, http://) carry a query and percent-escapes; a file path (nfs://, smb://, /storage)
	// is literal, and names like "Post-Credits Scene #1" or "100% Wolf" must stay whole
	if l := strings.ToLower(k); strings.HasPrefix(l, "plugin://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		if i := strings.IndexAny(k, "?#"); i >= 0 {
			k = k[:i]
		}
		if u, err := url.PathUnescape(k); err == nil {
			k = u
		}
	}
	b := baseName(k)
	if !mediaExt.MatchString(strings.ToLower(b)) {
		return ""
	}
	return b
}

// lookupKodiFile finds the Plex item for the file Kodi plays: by its literal name, then, for a path that
// looks %-escaped, by the unescaped name
func lookupKodiFile(st *beqstore.Store, file string) (fileItem, bool) {
	name := kodiFileName(file)
	if name == "" {
		return fileItem{}, false
	}
	if found, ok := files.lookup(st, name); ok {
		return found, true
	}
	if u, err := url.PathUnescape(name); err == nil && u != name {
		return files.lookup(st, u)
	}
	return fileItem{}, false
}

// fastStartEvent turns what Kodi started into a play event, or false when it can't be matched to a Plex item
func fastStartEvent(st *beqstore.Store, file, host string) (models.Event, bool) {
	ev := models.Event{Action: models.ActionPlay, EventType: models.EventTypePlex, PlayerIP: host, FastStart: true}
	var it fileItem
	if m := plexIDParam.FindStringSubmatch(file); m != nil {
		it.RatingKey = m[1]
		if found, ok := lookupKodiFile(st, file); ok && found.RatingKey == it.RatingKey {
			it = found
		}
	} else {
		found, ok := lookupKodiFile(st, file)
		if !ok {
			return ev, false
		}
		it = found
	}
	ev.Metadata = models.Metadata{Key: "/library/metadata/" + it.RatingKey, Title: it.Title, Year: it.Year, Type: models.MediaTypeMovie}
	if it.Kind == KindEpisode {
		ev.Metadata.Type = models.MediaTypeShow
	}
	return ev, true
}

// RunFastStart polls Kodi while the Kodi settings allow it, and hands a play event to enqueue when Kodi starts a
// file that isn't already being handled. It returns when ctx ends.
func RunFastStart(ctx context.Context, enqueue func(models.Event)) {
	log := logger.GetLogger()
	every, idle := fastStartEvery, fastStartIdle
	t := time.NewTicker(every)
	defer t.Stop()
	wake := make(chan struct{}, 1)
	go listenKodiPlay(ctx, wake)
	lastFile := ""
	var quietUntil time.Time // Kodi didn't answer: ask again only after this

	// check asks Kodi what's playing and starts the BEQ for a new file; true when Kodi reported a file
	check := func() bool {
		cfg := config.GetEZBeqConfig()
		if !cfg.Enabled || !cfg.KodiTrackLookup || !cfg.KodiFastStart {
			lastFile = ""
			return false
		}
		fastMu.Lock()
		player := lastPlayer
		fastMu.Unlock()
		kc := kodiClient(cfg, player)
		if kc == nil {
			quietUntil = time.Now().Add(idle) // no Kodi address yet (blank setting, no webhook seen)
			return false
		}
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		p, err := kc.NowPlaying(pctx)
		cancel()
		switch {
		case errors.Is(err, kodi.ErrNothingPlaying):
			lastFile = ""
			return false
		case err != nil:
			quietUntil = time.Now().Add(idle) // Kodi isn't answering: Plex's webhook covers it meanwhile
			return false
		case p.File == "":
			return false
		case p.File == lastFile:
			return true
		}
		lastFile = p.File
		ev, ok := fastStartEvent(beqstore.Get(), p.File, kodiHost(kc))
		if !ok && isKodiClip(p.File, cfg.KodiClipFolders) {
			ev, ok = clipEvent(beqstore.Get(), p.File, kodiHost(kc))
			if !ok {
				log.Warn("Kodi is playing a clip, but no film in the library matches the \"Title (Year)\" in its name", slog.String("file", p.File))
				return true
			}
		}
		if !ok {
			log.Debug("Kodi started a file GoWatchIt can't match to a Plex item yet; waiting for Plex's webhook", slog.String("file", p.File))
			return true
		}
		rk := ratingKeyOfKey(ev.Metadata.Key)
		if ev.KodiClip {
			// a clip isn't in Plex: no webhook will come to pair with, so nothing is marked or waited for (a mark
			// would make the film itself, played next, look like this play)
			log.Info("Kodi started a clip: choosing its film's BEQ now", slog.String("plex_item", rk),
				slog.String("title", ev.Metadata.Title), slog.String("kodi_file", p.File))
			enqueue(ev)
			return true
		}
		playMu.Lock()
		already := lastPlay != nil && !lastPlay.clip && lastPlay.subject.RatingKey == rk && time.Since(lastPlay.at) < 30*time.Second
		playMu.Unlock()
		if already || startedFromKodi(rk) {
			return true // Plex's webhook got there first, or this play was already started
		}
		markFastStart(rk)
		log.Info("Kodi started playing: choosing the BEQ now, before Plex's webhook", slog.String("plex_item", rk),
			slog.String("title", ev.Metadata.Title), slog.String("kodi_file", p.File))
		enqueue(ev)
		return true
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
			// Kodi just announced a play: ask right away, and a few more times while its player gets going
			quietUntil = time.Time{}
			for i := 0; i < kodiWakeTries; i++ {
				if check() || ctx.Err() != nil {
					break
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(kodiWakeGap):
				}
			}
			continue
		case <-t.C:
		}
		if time.Now().Before(quietUntil) {
			continue
		}
		check()
	}
}

var (
	kodiWakeTries = 15
	kodiWakeGap   = 100 * time.Millisecond
	// kodiListenRetry: wait before connecting to Kodi's notification port again (Kodi asleep, port off)
	kodiListenRetry = 15 * time.Second
	kodiNotifyPort  = kodi.NotifyPort
)

// listenKodiPlay keeps a connection to Kodi's notification port (9090) and wakes the fast start the moment Kodi
// announces a play, instead of waiting for the next once-a-second check. Without it (port off, Kodi asleep) the
// regular checks carry on as before.
func listenKodiPlay(ctx context.Context, wake chan<- struct{}) {
	log := logger.GetLogger()
	for ctx.Err() == nil {
		cfg := config.GetEZBeqConfig()
		fastMu.Lock()
		player := lastPlayer
		fastMu.Unlock()
		if kc := kodiClient(cfg, player); kc != nil && cfg.Enabled && cfg.KodiTrackLookup && cfg.KodiFastStart {
			began := time.Now()
			err := kc.ListenForPlayer(ctx, kodiNotifyPort, func(note string) {
				switch note {
				case kodi.NotePlay, kodi.NoteAVStart:
					select {
					case wake <- struct{}{}:
					default:
					}
					go clipNote(note)
				case kodi.NotePause, kodi.NoteResume, kodi.NoteStop:
					go clipNote(note)
				}
			})
			if ctx.Err() != nil {
				return
			}
			if time.Since(began) > 5*time.Second {
				log.Debug("Kodi's notification connection closed; checking once a second until it's back", slog.Any("error", err))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(kodiListenRetry):
		}
	}
}

func kodiHost(kc *kodi.Client) string {
	u, err := url.Parse(kc.URL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
