// Package beqflow runs BEQ selection for playback and for the library scan: it gathers the file's details from
// Plex (and Kodi for the playing track), the catalogue entries from ezBEQ and the user's decisions, runs the
// rules (package beq), then loads, holds or unloads, and records the result for the "Current matches" page.
package beqflow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/homeassistant"
	"github.com/iloveicedgreentea/go-plex/internal/kodi"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/internal/plex"
	"github.com/iloveicedgreentea/go-plex/models"
)

// Kind of title
const (
	KindMovie   = "movie"
	KindEpisode = "episode"
	KindClip    = "clip"
)

// Subject is one title: the file and how it was looked at
type Subject struct {
	TitleKey  string   `json:"titleKey"`
	RatingKey string   `json:"ratingKey"`
	Title     string   `json:"title"`
	Year      int      `json:"year"`
	Kind      string   `json:"kind"`
	Parent    string   `json:"parent,omitempty"` // post-credits clip: the film; episode: the show
	TMDB      string   `json:"tmdb"`
	File      beq.File `json:"file"`
	Track     string   `json:"track"`       // human description of the playing track
	TrackFrom string   `json:"trackSource"` // "kodi", "plex", or "plex (kodi did not answer)"
	CodecFrom string   `json:"codecSource"` // "exact", "original logic"
	KindFrom  string   `json:"kindSource"`  // how the kind was decided, in words for the page
	FileName  string   `json:"fileName"`
	Path      string   `json:"path"` // the file's full path, as Plex has it
	kodiIndex int
	others    []otherTrack // the file's other audio tracks: one may have a BEQ when the playing one has none
	kodi      *kodi.Client // Kodi's track maps to Plex's: switches can be followed
	kodiWatch *kodi.Client // Kodi answered for this file: watch it for a missed resume/stop
}

// otherTrack is one of the file's audio tracks that isn't playing
type otherTrack struct {
	Position int    // 0-based, as Plex and Kodi count
	Label    string // "Spanish DTS-HD MA 2.0"
	File     beq.File
}

// MatchView is what the "Current matches" page shows for a title
type MatchView struct {
	Subject    Subject    `json:"subject"`
	Status     beq.Status `json:"status"`
	Chosen     *beq.Entry `json:"chosen,omitempty"`
	ChosenText string     `json:"chosenText"`
	Codec      string     `json:"codec"`
	Why        string     `json:"why"`
	// AltTrack: no BEQ for the playing track, but one for another track of the file ("track 1 (Spanish DTS-HD MA 2.0)")
	AltTrack   string          `json:"altTrack,omitempty"`
	Held       *beq.Candidate  `json:"held,omitempty"`
	Ties       []beq.Entry     `json:"ties,omitempty"`
	Candidates []beq.Candidate `json:"candidates"`
	Override   *beq.Override   `json:"override,omitempty"`
	CheckedAt  int64           `json:"checkedAt"`
	Source     string          `json:"source"` // "playback" or "scan"
}

// ---- building the subject ----

// Describe builds the subject for a Plex item. playerIP and useKodi let it ask Kodi for the playing track.
func Describe(ctx context.Context, pc *plex.PlexClient, mc *models.MediaContainer, cfg models.EZBEQConfig, playerIP string, useKodi bool) Subject {
	log := logger.GetLoggerFromContext(ctx)
	v := &mc.Video
	year, _ := strconv.Atoi(firstNonEmpty(attrYear(mc), "0"))
	s := Subject{
		RatingKey: v.RatingKey,
		Title:     v.Title,
		Year:      year,
		Kind:      KindMovie,
		TMDB:      plex.TMDBOf(mc),
		FileName:  baseName(v.Media.Part.File),
		Path:      v.Media.Part.File,
		kodiIndex: -1,
	}
	classify(&s, mc, cfg, log)
	if s.Kind == KindEpisode && s.Parent != "" && !strings.HasPrefix(s.Title, s.Parent) {
		// "Hawkeye S01E03 · Echoes", so notifications and the review queue name the show
		label := s.Parent
		if s.File.Season > 0 && s.File.Episode > 0 {
			label += fmt.Sprintf(" S%02dE%02d", s.File.Season, s.File.Episode)
		}
		s.Title = label + " · " + s.Title
	}
	s.TitleKey = beqstore.TitleKey(v.RatingKey, s.TMDB, s.Title, s.Year)

	tracks := plex.AudioTracks(mc)
	track, found := plex.PlexTrack(tracks)
	s.TrackFrom = "plex"
	if useKodi && cfg.KodiTrackLookup {
		kc := kodiClient(cfg, playerIP)
		if kc != nil {
			p, err := nowPlaying(ctx, kc, kodiTimeout(cfg))
			switch {
			case errors.Is(err, kodi.ErrNothingPlaying):
				// the play event can arrive before Kodi's player is up: use Plex's track now, and let the
				// watcher correct it once Kodi reports the track
				s.TrackFrom = "plex (kodi not playing yet)"
				if found {
					s.kodiIndex, s.kodi = track.Position, kc
				}
				s.kodiWatch = kc
				log.Info("Kodi isn't playing yet, using Plex's stored track and watching Kodi")
			case err != nil:
				s.TrackFrom = "plex (kodi did not answer)"
				log.Warn("Kodi track lookup failed, using Plex's stored track", slog.Any("error", err))
			case !sameFile(p.File, v.RatingKey, v.Media.Part.File) && !clipPlaying(ctx, p.File):
				s.TrackFrom = "plex (kodi is playing a different file)"
				log.Warn("Kodi is playing a different file, using Plex's stored track", slog.String("kodi_file", p.File),
					slog.String("plex_file", v.Media.Part.File))
			case p.Current.Index < 0 || p.Current.Index >= len(tracks) || (len(p.Streams) > 0 && len(p.Streams) != len(tracks)):
				s.TrackFrom = "plex (kodi's tracks don't line up with plex's)"
				s.kodiWatch = kc
				log.Warn("Kodi's audio tracks don't match Plex's, using Plex's stored track",
					slog.Int("kodi_index", p.Current.Index), slog.Int("kodi_tracks", len(p.Streams)), slog.Int("plex_tracks", len(tracks)))
			default:
				track, found = tracks[p.Current.Index], true
				s.TrackFrom = "kodi"
				s.kodiIndex = p.Current.Index
				s.kodi, s.kodiWatch = kc, kc
				log.Info("Kodi reports the playing track", slog.Int("index", p.Current.Index), slog.String("kodi_codec", p.Current.Codec))
			}
		}
	}
	describeTrack(&s, track, found, cfg, ctx)
	for _, t := range tracks {
		if found && t.Position == track.Position {
			continue
		}
		o := Subject{File: s.File}
		describeTrack(&o, t, true, cfg, ctx)
		if o.File.Codec == "" {
			continue // the original logic's guesses aren't firm enough to point at another track
		}
		lang := "Unknown language"
		if l := plex.Languages(t.LanguageCode); len(l) > 0 {
			lang = l[0]
		}
		s.others = append(s.others, otherTrack{Position: t.Position, Label: lang + " " + o.File.Codec, File: o.File})
	}
	s.File.Resolution = plex.Resolution(v.Media.VideoResolution)
	s.File.Edition = plex.EditionOf(mc)
	s.File.FileName = s.FileName
	return s
}

// nowPlaying asks Kodi, retrying briefly while its player is still starting
func nowPlaying(ctx context.Context, kc *kodi.Client, timeout time.Duration) (kodi.Playing, error) {
	var p kodi.Playing
	var err error
	for try := 0; try < 3; try++ {
		kctx, cancel := context.WithTimeout(ctx, timeout)
		p, err = kc.NowPlaying(kctx)
		cancel()
		if !errors.Is(err, kodi.ErrNothingPlaying) {
			return p, err
		}
		select {
		case <-ctx.Done():
			return p, err
		case <-time.After(retryWait):
		}
	}
	return p, err
}

// retryWait between Kodi checks while its player starts (a variable so tests can shorten it)
var retryWait = time.Second

// classify works out whether the item is a movie, a TV episode or a post-credits clip.
//
// A Plex TV library item is an episode (Plex knows the show, season and episode). Otherwise the "Media folders"
// setting decides: a movies folder holds movies, a tv folder episodes, and a mixed folder (or one not listed)
// is decided per file: an episode-like file name ("Show.Name.101.Title", "Show - S01E02") is an episode, else
// a post-credits title is a clip, else a movie. Clip titles count in movies folders too.
func classify(s *Subject, mc *models.MediaContainer, cfg models.EZBEQConfig, log *slog.Logger) {
	v := &mc.Video
	path := v.Media.Part.File
	if strings.EqualFold(v.Type, "episode") {
		se, _ := strconv.Atoi(v.ParentIndex)
		ep, _ := strconv.Atoi(v.Index)
		s.Kind, s.Parent = KindEpisode, plex.CleanShowName(v.GrandparentTitle)
		s.File.Season, s.File.Episode = se, ep
		s.File.Special = strings.TrimSpace(v.ParentIndex) == "0" && ep > 0
		s.KindFrom = "TV episode: from a Plex TV library"
		return
	}
	folderType, where := plex.FolderBoth, "not in a listed media folder, so decided by its name"
	folders, err := plex.ParseFolders(cfg.MediaFolders)
	if err != nil {
		log.Error("Media folders setting is not valid, deciding by file name", slog.Any("error", err))
	} else if f, ok := plex.MatchFolder(path, folders); ok {
		folderType = f.Type
		where = fmt.Sprintf("in %s (a %s folder)", f.Path, map[string]string{plex.FolderMovies: "Movies only", plex.FolderTV: "TV only", plex.FolderBoth: "Movies and TV"}[f.Type])
	}
	pats, err := plex.Patterns(cfg.EpisodeFilePatterns, plex.DefaultEpisodeFilePatterns)
	if err != nil {
		log.Error("Episode file pattern setting is not valid, using the built-in one", slog.Any("error", err))
		pats, _ = plex.Patterns("", plex.DefaultEpisodeFilePatterns)
	}
	clipPats, err := plex.Patterns(cfg.ClipTitlePatterns, plex.DefaultClipTitlePatterns)
	if err != nil {
		log.Error("Post-credits clip pattern setting is not valid, using the built-in one", slog.Any("error", err))
		clipPats, _ = plex.Patterns("", plex.DefaultClipTitlePatterns)
	}
	switch folderType {
	case plex.FolderTV:
		s.Kind = KindEpisode
		if show, season, ep, ok := plex.EpisodeFromFileNameWith(path, pats); ok {
			s.Parent, s.File.Season, s.File.Episode, s.File.Special = show, season, ep, season == 0
			s.KindFrom = "TV episode: " + where + "; show, season and episode from the file name"
			return
		}
		s.Parent = firstNonEmpty(plex.ShowFromFolder(path), plex.CleanShowName(v.Title))
		s.KindFrom = "TV episode: " + where + "; show from its folder, no season/episode in the file name, so any of the show's BEQs can match"
		return
	case plex.FolderBoth:
		if show, season, ep, ok := plex.EpisodeFromFileNameWith(path, pats); ok {
			s.Kind, s.Parent = KindEpisode, show
			s.File.Season, s.File.Episode, s.File.Special = season, ep, season == 0
			s.KindFrom = "TV episode: " + where + "; the file name looks like an episode"
			return
		}
	}
	if parent := plex.ParentOfClipWith(v.Title, clipPats); parent != "" {
		s.Kind, s.Parent = KindClip, parent
		s.KindFrom = "Post-credits clip: " + where + "; the title looks like one, so it uses " + parent + "'s BEQ"
		return
	}
	s.KindFrom = "Movie: " + where
}

// Classification is what the "check a file" box on the Current matches page shows
type Classification struct {
	Kind     string   `json:"kind"`
	Show     string   `json:"show,omitempty"`
	Film     string   `json:"film,omitempty"`
	Season   int      `json:"season,omitempty"`
	Episode  int      `json:"episode,omitempty"`
	How      string   `json:"how"`
	Skipped  bool     `json:"skipped"`
	SkipWhy  string   `json:"skipWhy,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// Classify shows how a file in a movie library would be treated with the current settings (no Plex needed):
// path is the file path as Plex sees it, title the Plex title
func Classify(path, title string, cfg models.EZBEQConfig) Classification {
	mc := &models.MediaContainer{}
	mc.Video.Type, mc.Video.Title = "movie", title
	mc.Video.Media.Part.File = path
	s := Subject{Kind: KindMovie, Title: title}
	c := Classification{}
	if _, err := plex.ParseFolders(cfg.MediaFolders); err != nil {
		c.Warnings = append(c.Warnings, "Your media folders setting has an error, so every file is decided by its name: "+err.Error())
	}
	if _, err := plex.Patterns(cfg.EpisodeFilePatterns, plex.DefaultEpisodeFilePatterns); err != nil {
		c.Warnings = append(c.Warnings, "Your episode file name patterns have an error, so the built-in ones are used: "+err.Error())
	}
	if _, err := plex.Patterns(cfg.ClipTitlePatterns, plex.DefaultClipTitlePatterns); err != nil {
		c.Warnings = append(c.Warnings, "Your clip title patterns have an error, so the built-in ones are used: "+err.Error())
	}
	classify(&s, mc, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.Kind, c.How = s.Kind, s.KindFrom
	switch s.Kind {
	case KindEpisode:
		c.Show, c.Season, c.Episode = s.Parent, s.File.Season, s.File.Episode
	case KindClip:
		c.Film = s.Parent
	}
	c.Skipped, c.SkipWhy = skipped(s, mc, cfg)
	return c
}

// sameFile: is Kodi playing this Plex item? PlexKodiConnect add-on paths carry plex_id; direct paths (smb://,
// nfs://, local) end in the same file name. Anything else (an http stream from Plex, no file) can't be told
// apart and counts as the same, so the Kodi answer is used as before.
func sameFile(kodiFile, ratingKey, plexFile string) bool {
	k := strings.TrimSpace(kodiFile)
	if k == "" {
		return true
	}
	if m := plexIDParam.FindStringSubmatch(k); m != nil {
		return ratingKey == "" || m[1] == ratingKey
	}
	lk := strings.ToLower(k)
	if strings.HasPrefix(lk, "http://") || strings.HasPrefix(lk, "https://") || strings.HasPrefix(lk, "plugin://") {
		return true
	}
	if i := strings.IndexAny(k, "?#"); i >= 0 {
		k = k[:i]
	}
	if u, err := url.PathUnescape(k); err == nil {
		k = u
	}
	kb, pb := strings.ToLower(baseName(k)), strings.ToLower(baseName(plexFile))
	if pb == "" || !mediaExt.MatchString(kb) {
		return true
	}
	return kb == pb
}

var mediaExt = regexp.MustCompile(`\.(mkv|mp4|m4v|avi|ts|m2ts|iso|mov|wmv|mpg|mpeg|webm)$`)

var plexIDParam = regexp.MustCompile(`[?&]plex_id=(\d+)`)

func kodiTimeout(cfg models.EZBEQConfig) time.Duration {
	if cfg.KodiTimeoutSeconds > 0 {
		return time.Duration(cfg.KodiTimeoutSeconds) * time.Second
	}
	return 4 * time.Second
}

func kodiPoll(cfg models.EZBEQConfig) (time.Duration, int) {
	every, confirm := 5*time.Second, 2
	if cfg.KodiPollSeconds > 0 {
		every = time.Duration(cfg.KodiPollSeconds) * time.Second
	}
	if cfg.KodiConfirmPolls > 0 {
		confirm = cfg.KodiConfirmPolls
	}
	return every, confirm
}

// describeTrack fills in codec and language for the chosen track
func describeTrack(s *Subject, t plex.AudioTrack, found bool, cfg models.EZBEQConfig, ctx context.Context) {
	if !found {
		s.Track = "no audio track"
		return
	}
	s.Track = fmt.Sprintf("track %d: %s", t.Position+1, firstNonEmpty(t.ExtendedDisplayTitle, t.DisplayTitle, t.Codec))
	s.File.Languages = plex.Languages(t.LanguageCode)
	s.File.Codec, s.File.CodecAlternatives = "", nil
	if cfg.ExactCodecDetection {
		if c, aliases, ok := plex.ExactCodec(t); ok {
			s.File.Codec, s.File.CodecAlternatives, s.CodecFrom = c, aliases, "exact"
			return
		}
	}
	// GoWatchIt's original logic, on the chosen track's display names
	s.CodecFrom = "original logic"
	orig := plex.MapPlexToBeqAudioCodec(ctx, t.DisplayTitle, t.ExtendedDisplayTitle)
	s.File.CodecAlternatives = originalAlternatives(orig)
}

// originalAlternatives expands the original logic's "maybe" codes into the codes it tried, in order
func originalAlternatives(c models.CodecName) []string {
	switch c {
	case models.CodecAtmosMaybe:
		return []string{"TrueHD 7.1", "Atmos"}
	case models.CodecDDPAtmos5Maybe:
		return []string{"DD+ Atmos", "DD+ 5.1", "DD+"}
	case models.CodecDDPAtmos7Maybe:
		return []string{"DD+ Atmos", "DD+ 7.1", "DD+"}
	case "", "Empty":
		return nil
	}
	return []string{string(c)}
}

var yearAttr = regexp.MustCompile(`\(((?:19|20)\d{2})\)`)

func attrYear(mc *models.MediaContainer) string {
	// Plex's year isn't in the parsed item; the caller passes it in when it knows it (webhook, library listing).
	// Otherwise take the last "(1993)" in the file name, else in the folders
	p := mc.Video.Media.Part.File
	for _, part := range []string{baseName(p), p} {
		if m := yearAttr.FindAllStringSubmatch(part, -1); len(m) > 0 {
			return m[len(m)-1][1]
		}
	}
	return ""
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func kodiClient(cfg models.EZBEQConfig, playerIP string) *kodi.Client {
	addr := strings.TrimSpace(cfg.KodiURL)
	if addr == "" {
		addr = strings.TrimSpace(playerIP)
	}
	if addr == "" {
		return nil
	}
	return kodi.NewClientWith(addr, cfg.KodiUser, cfg.KodiPassword, cfg.KodiPort, kodiTimeout(cfg))
}

// ---- catalogue entries ----

var normTitle = regexp.MustCompile(`[^a-z0-9]+`)

func titleKey(s string) string {
	s = strings.NewReplacer("&", "and", "’", "", "'", "").Replace(strings.ToLower(s))
	return normTitle.ReplaceAllString(s, "")
}

func sameTitle(a, b string) bool {
	return titleKey(a) == titleKey(b)
}

// entryNamed: the entry's title or alternative title is the name (punctuation and case ignored)
func entryNamed(e beq.Entry, name string) bool {
	return sameTitle(e.Title, name) || (e.AltTitle != "" && sameTitle(e.AltTitle, name))
}

var searchWords = regexp.MustCompile(`[A-Za-z0-9]+`)

// searchWord picks the word to send to ezBEQ's text search for a name. ezBEQ only finds titles that contain the
// exact text sent, so "Daredevil Born Again" would miss "Daredevil: Born Again"; one distinctive word finds it,
// and the results are then narrowed to the exact name here. The longest word is the most distinctive.
func searchWord(name string) string {
	best := ""
	for _, w := range searchWords.FindAllString(name, -1) {
		if len(w) > len(best) {
			best = w
		}
	}
	return strings.ToLower(best)
}

// searchCache holds catalogue searches during a library scan (one search per TV show, not per episode);
// playCache keeps playback's searches for a while, so a resume, a replay or the next clip of the same film doesn't
// ask ezBEQ again. Both are cleared when the catalogue is refreshed.
var (
	searchMu    sync.Mutex
	searchCache map[string][]beq.Entry
	playCache   = map[string]playSearch{}
)

type playSearch struct {
	at      time.Time
	entries []beq.Entry
}

const (
	playCacheFor = 30 * time.Minute
	playCacheMax = 200
)

func scanning() bool {
	searchMu.Lock()
	defer searchMu.Unlock()
	return searchCache != nil
}

func search(c *ezbeq.BeqClient, q url.Values) ([]beq.Entry, error) {
	key := q.Encode()
	searchMu.Lock()
	if searchCache != nil {
		if e, ok := searchCache[key]; ok {
			searchMu.Unlock()
			return e, nil
		}
	} else if p, ok := playCache[key]; ok && time.Since(p.at) < playCacheFor {
		searchMu.Unlock()
		return p.entries, nil
	}
	searchMu.Unlock()
	e, err := c.SearchEntries(q)
	if err != nil {
		return nil, err
	}
	e = fixWarnings(e)
	searchMu.Lock()
	if searchCache != nil {
		searchCache[key] = e
	} else {
		if len(playCache) >= playCacheMax {
			playCache = map[string]playSearch{}
		}
		playCache[key] = playSearch{time.Now(), e}
	}
	searchMu.Unlock()
	return e, nil
}

// forgetSearches: the catalogue changed (or a decision did): searches are made again
func forgetSearches() {
	searchMu.Lock()
	defer searchMu.Unlock()
	if searchCache != nil {
		searchCache = map[string][]beq.Entry{}
	}
	playCache = map[string]playSearch{}
}

// Entries fetches the catalogue entries for the subject
func Entries(c *ezbeq.BeqClient, s Subject) ([]beq.Entry, error) {
	q := url.Values{}
	q.Set("limit", "all")
	switch s.Kind {
	case KindEpisode:
		q.Set("text", searchWord(s.Parent))
		q.Add("contenttypes", "TV")
		all, err := search(c, q)
		if err != nil {
			return nil, err
		}
		return EpisodeEntries(all, s.Parent), nil
	case KindClip:
		q.Set("text", searchWord(s.Parent))
		all, err := search(c, q)
		if err != nil {
			return nil, err
		}
		return ClipEntries(all, s.Parent, s.Year), nil
	}
	if s.TMDB == "" {
		return nil, ErrNoTMDB
	}
	q.Set("tmdbid", s.TMDB)
	all, err := search(c, q)
	if err != nil {
		return nil, err
	}
	out := []beq.Entry{}
	for _, e := range all {
		if !strings.EqualFold(e.ContentType, "TV") {
			out = append(out, e)
		}
	}
	return out, nil
}

// EpisodeEntries narrows search results to the show's TV entries
func EpisodeEntries(all []beq.Entry, show string) []beq.Entry {
	out := []beq.Entry{}
	for _, e := range all {
		if strings.EqualFold(e.ContentType, "TV") && entryNamed(e, show) {
			out = append(out, e)
		}
	}
	return out
}

// ClipEntries narrows search results to the film's entries. Clips often have no year in Plex; with one, a year
// either side is allowed (release vs production year)
func ClipEntries(all []beq.Entry, film string, year int) []beq.Entry {
	out := []beq.Entry{}
	for _, e := range all {
		if !strings.EqualFold(e.ContentType, "TV") && entryNamed(e, film) && (year == 0 || abs(int(e.Year)-year) <= 1) {
			out = append(out, e)
		}
	}
	return out
}

// pinnedByHand: the title's pin when it names the BEQ's catalogue title (pinned via "Find a BEQ"), else nil
func pinnedByHand(st *beqstore.Store, titleKey string) (*beq.Override, error) {
	if st == nil {
		return nil, nil
	}
	o, err := st.Override(titleKey)
	if err != nil || o == nil || o.Mode != beq.OverridePin || strings.TrimSpace(o.EntryTitle) == "" {
		return nil, err
	}
	return o, nil
}

// withPinned adds a BEQ pinned by hand ("Find a BEQ") that the title's own search doesn't return, found again by
// its catalogue title (so an updated version is still noticed); entries unchanged when it's already there or gone
func withPinned(c *ezbeq.BeqClient, entries []beq.Entry, o *beq.Override) []beq.Entry {
	if o == nil || o.Mode != beq.OverridePin || o.EntryID == "" || strings.TrimSpace(o.EntryTitle) == "" || c == nil {
		return entries
	}
	for i := range entries {
		if entries[i].ID == o.EntryID || (o.Digest != "" && entries[i].Digest == o.Digest) {
			return entries
		}
	}
	q := url.Values{}
	q.Set("limit", "all")
	q.Set("text", searchWord(o.EntryTitle))
	found, err := search(c, q)
	if err != nil {
		return entries
	}
	for _, e := range found {
		if e.ID == o.EntryID || (o.Digest != "" && e.Digest == o.Digest) {
			return append(append([]beq.Entry(nil), entries...), e)
		}
	}
	return entries
}

// ErrNoTMDB: Plex has no TMDB id for the movie, so its BEQs can't be looked up
var ErrNoTMDB = errors.New("Plex has no TMDB ID for this file")

// Settings from the config
func Settings(cfg models.EZBEQConfig) beq.Settings {
	return beq.Settings{
		AuthorOrder:            strings.Split(cfg.PreferredAuthor, ","),
		Blacklist:              strings.Split(cfg.BlacklistAuthor, ","),
		HoldAI:                 cfg.HoldAICreated,
		AutoApproveThreadCuts:  cfg.AutoApproveThreadCuts,
		ApproveResolutionNotes: cfg.ApproveResolutionNotes,
		ApproveCodecNotes:      cfg.ApproveCodecNotes,
		UnknownLanguage:        cfg.UnknownLanguage,
		UHDTrusted:             uhdTrusted(cfg.PreferredAuthor, cfg.UHDTrustThrough),
	}
}

// uhdTrusted: the authors at or above the UHD trust line in the author order (none when the line names no one in
// the list)
func uhdTrusted(order, through string) []string {
	through = strings.ToLower(strings.TrimSpace(through))
	out := []string{}
	for _, a := range strings.Split(order, ",") {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		out = append(out, a)
		if strings.ToLower(a) == through {
			return out
		}
	}
	return nil
}

// Evaluate runs the rules for a subject
func Evaluate(c *ezbeq.BeqClient, st *beqstore.Store, cfg models.EZBEQConfig, s Subject) (MatchView, error) {
	entries, searchErr := Entries(c, s)
	if searchErr != nil {
		// the title's own search can't run (e.g. no TMDB id in Plex), but a BEQ pinned by hand still applies
		if o, _ := pinnedByHand(st, s.TitleKey); o == nil {
			return MatchView{Subject: s, Status: beq.StatusNoMatch, Why: searchErr.Error()}, searchErr
		}
		entries = nil
	}
	var err error
	var d *beq.Decisions
	if st != nil {
		if d, err = st.Decisions(s.TitleKey, ThreadCuts(entries)); err != nil {
			return MatchView{}, err
		}
	} else {
		d = &beq.Decisions{ThreadCuts: ThreadCuts(entries)}
	}
	d.OwnedEditions = ownedEditions(st, s)
	entries = withPinned(c, entries, d.Override)
	if searchErr != nil && len(entries) == 0 {
		// the pinned BEQ couldn't be fetched either (ezBEQ unreachable?): report the search error, not "no BEQ"
		return MatchView{Subject: s, Status: beq.StatusNoMatch, Why: searchErr.Error()}, searchErr
	}
	r := beq.Select(s.File, entries, Settings(cfg), d)
	v := MatchView{
		Subject: s, Status: r.Status, Chosen: r.Chosen, Codec: r.Codec, Why: r.Why, Held: r.Held,
		Ties: r.Ties, Candidates: r.Candidates, Override: d.Override, CheckedAt: time.Now().Unix(),
	}
	if r.Chosen != nil {
		v.ChosenText = r.Chosen.LabelAmong(entries)
	}
	if r.Status == beq.StatusNoMatch {
		// another track of the same file may have a BEQ (El Mariachi: Plex plays the English dub, the BEQ is for
		// the Spanish original): say so, so the track can be switched in Plex. Nothing is loaded from it.
		for _, o := range s.others {
			f := s.File
			f.Codec, f.CodecAlternatives, f.Languages = o.File.Codec, o.File.CodecAlternatives, o.File.Languages
			if alt := beq.Select(f, entries, Settings(cfg), d); alt.Status == beq.StatusLoads {
				v.AltTrack = fmt.Sprintf("track %d (%s)", o.Position+1, o.Label)
				v.Why = fmt.Sprintf("%s. Track %d (%s) has one: switch it in Plex", strings.TrimSuffix(r.Why, "."), o.Position+1, o.Label)
				break
			}
		}
	}
	stripFilters(&v)
	return v, nil
}

// stripFilters drops the filter lists (only needed to spot placeholders) so stored matches stay small
func stripFilters(v *MatchView) {
	if v.Chosen != nil {
		c := *v.Chosen
		c.Filters = nil
		v.Chosen = &c
	}
	if v.Held != nil {
		h := *v.Held
		h.Entry.Filters = nil
		v.Held = &h
	}
	for i := range v.Candidates {
		v.Candidates[i].Entry.Filters = nil
	}
	for i := range v.Ties {
		v.Ties[i].Filters = nil
	}
}

// record stores the match and puts a held BEQ in the review queue; it returns true when the queue item is new
func record(st *beqstore.Store, v MatchView) bool {
	if st == nil {
		return false
	}
	if v.Candidates == nil {
		v.Candidates = []beq.Candidate{} // the page expects a list, not null
	}
	if err := st.SaveMatch(v.Subject.TitleKey, v.Subject.RatingKey, v.Subject.Title, v.Subject.Year, v); err != nil {
		logger.GetLogger().Error("saving BEQ match", slog.Any("error", err))
	}
	if v.Status != beq.StatusHeld || v.Held == nil || v.Held.Hold == nil {
		if err := st.ResolveTitle(v.Subject.TitleKey, "", ""); err != nil {
			logger.GetLogger().Error("tidying the review queue", slog.Any("error", err))
		}
		return false
	}
	if err := st.ResolveTitle(v.Subject.TitleKey, v.Held.Entry.ID, v.Held.Entry.Digest); err != nil {
		logger.GetLogger().Error("tidying the review queue", slog.Any("error", err))
	}
	h := v.Held.Hold
	isNew, err := st.Enqueue(beqstore.QueueItem{
		EntryID: v.Held.Entry.ID, Digest: v.Held.Entry.Digest, TitleKey: v.Subject.TitleKey,
		Title: QueueTitle(v.Subject), Year: v.Subject.Year, Label: v.Held.Entry.Label(),
		Kind: string(h.Kind), Category: string(h.Category), Text: h.Text, RelabelTo: h.RelabelTo, Ties: v.Ties,
	})
	if err != nil {
		logger.GetLogger().Error("queueing held BEQ", slog.Any("error", err))
	}
	return isNew
}

// ---- playback ----

var (
	watcher  kodi.Watcher
	playMu   sync.Mutex
	lastPlay *playState
	// applyMu: one selection at a time (a play event and a track switch must not load BEQs over each other)
	applyMu sync.Mutex
)

// skipped: titles that never get a BEQ by setting (TV off)
func skipped(s Subject, mc *models.MediaContainer, cfg models.EZBEQConfig) (bool, string) {
	// the TV switch covers Plex TV libraries, as before; episodes kept with the movies follow the movies
	if strings.EqualFold(mc.Video.Type, "episode") && !cfg.EnableTVBEQ {
		return true, "TV BEQ is off in the settings"
	}
	return false, ""
}

type playState struct {
	at      time.Time // when this play was handled
	subject Subject
	mc      models.MediaContainer
	req     models.BeqSearchRequest
	paused  bool // paused in Plex or Kodi: an approval loads on resume, not straight away
	clip    bool // a Kodi clip (not in Plex): Kodi's notifications pause, resume and stop it
}

// StopWatching ends the watch on Kodi (stop, a new title)
func StopWatching() { watcher.Stop() }

// WebhookArrived tells the Kodi watch about a play/resume/pause/stop webhook the moment it arrives, before it is
// handled (that takes Plex lookups), so the backstop never acts on something Plex did report
func WebhookArrived(a models.Action) {
	switch a {
	case models.ActionPlay, models.ActionResume:
		setPaused(false)
		watcher.SetPaused(false)
	case models.ActionPause:
		forgetFastStarts()
		setPaused(true)
		Paused()
	case models.ActionStop:
		forgetFastStarts()
		watcher.Stop()
		playMu.Lock()
		lastPlay = nil // nothing is playing: the Active page shows nothing, an approval loads nothing
		playMu.Unlock()
	}
}

func setPaused(v bool) {
	playMu.Lock()
	if lastPlay != nil {
		lastPlay.paused = v
	}
	playMu.Unlock()
}

// ActiveView: what's playing now, for the Active page
type ActiveView struct {
	Playing  bool   `json:"playing"`
	Paused   bool   `json:"paused"`
	TitleKey string `json:"titleKey,omitempty"`
	Since    int64  `json:"since,omitempty"`
}

// Active reports the title playing now (the last play GoWatchIt handled that hasn't stopped)
func Active() ActiveView {
	playMu.Lock()
	defer playMu.Unlock()
	if lastPlay == nil {
		return ActiveView{}
	}
	return ActiveView{Playing: true, Paused: lastPlay.paused, TitleKey: lastPlay.subject.TitleKey, Since: lastPlay.at.Unix()}
}

// ReloadIfPlaying chooses and loads the BEQ again for titleKey if it is playing now and not paused (after an
// approval, a block or a Manual Override). It reports whether it did; if not, the caller rechecks the title instead.
func ReloadIfPlaying(titleKey string) bool {
	playMu.Lock()
	p := lastPlay
	ok := p != nil && !p.paused && titleKey != "" && p.subject.TitleKey == titleKey
	playMu.Unlock()
	if !ok {
		return false
	}
	log := logger.GetLogger()
	beqClient, err := ezbeq.NewClient()
	if err != nil {
		log.Error("ezBEQ client", slog.Any("error", err))
		return false
	}
	ha, _ := homeassistant.NewClient()
	applyMu.Lock()
	defer applyMu.Unlock()
	playMu.Lock()
	stale := lastPlay != p || p.paused
	s := p.subject
	playMu.Unlock()
	if stale {
		return false
	}
	log.Info("Decision made while playing: choosing the BEQ again", slog.String("title", s.Title))
	req := p.req
	if err := apply(context.Background(), s, beqClient, ha, &req, config.GetEZBeqConfig(), "approved while playing"); err != nil {
		log.Error("BEQ after a decision while playing", slog.Any("error", err))
	}
	return true
}

// safetyNet: the Kodi backstop is part of "Use Kodi Playback Signals" (KodiFastStart); KodiBackstop, no longer
// in the web UI, stays on unless switched off in the database
func safetyNet(cfg models.EZBEQConfig) bool { return cfg.KodiFastStart && cfg.KodiBackstop }

// Paused: Plex's pause webhook arrived. With the Kodi backstop on, the watch carries on so that Kodi playing again
// without a resume webhook still reloads the BEQ; otherwise it ends, as before.
func Paused() {
	if safetyNet(config.GetEZBeqConfig()) {
		watcher.SetPaused(true)
		return
	}
	watcher.Stop()
}

// Play selects and loads the BEQ for a starting (or resuming) title
func Play(ctx context.Context, event *models.Event, pc *plex.PlexClient, beqClient *ezbeq.BeqClient, ha *homeassistant.HomeAssistantClient, req *models.BeqSearchRequest) (err error) {
	log := logger.GetLoggerFromContext(ctx)
	cfg := config.GetEZBeqConfig()
	if !cfg.Enabled || beqClient == nil || req == nil {
		return nil
	}
	rk := ratingKeyOfKey(event.Metadata.Key)
	switch {
	case event.FastStart:
		defer func() {
			if err != nil {
				forgetFastStart(rk) // Plex's own webhook will try again
			}
		}()
	case event.Action == models.ActionPlay && takeFastStart(rk):
		log.Info("Plex's play webhook for a title already started from Kodi's play signal: nothing more to do",
			slog.String("title", event.Metadata.Title))
		return nil
	}
	if event.KodiClip {
		ctx = withClipFile(ctx, event.KodiFile)
	}
	StopWatching()
	applyMu.Lock()
	defer applyMu.Unlock()
	playMu.Lock()
	lastPlay = nil // a switch watcher from the previous title must not act on this one
	playMu.Unlock()
	mc, plexYear, err := pc.MediaDataYear(ctx, event.Metadata.Key)
	if err != nil {
		unload(log, beqClient, req)
		return fmt.Errorf("plex metadata: %w", err)
	}
	s := Describe(ctx, pc, &mc, cfg, event.PlayerIP, true)
	if y := firstPositive(event.Metadata.Year, plexYear); y > 0 && s.Kind != KindEpisode {
		s.Year = y // Plex's own year beats one read from the file name
	}
	if s.TMDB == "" && s.Kind == KindMovie {
		s.TMDB = event.Metadata.TMDB
	}
	s.TitleKey = beqstore.TitleKey(s.RatingKey, s.TMDB, s.Title, s.Year)
	if ctx.Err() != nil {
		return nil // stopped or another event arrived while looking it up
	}
	if skip, why := skipped(s, &mc, cfg); skip {
		log.Info("No BEQ for this title: "+why, slog.String("title", s.Title))
		unload(log, beqClient, req)
		return nil
	}
	log.Info("BEQ selection",
		slog.String("title", s.Title), slog.String("kind", s.Kind), slog.String("track", s.Track),
		slog.String("track_source", s.TrackFrom), slog.String("codec", s.File.Codec),
		slog.Any("codec_alternatives", s.File.CodecAlternatives), slog.String("codec_source", s.CodecFrom),
		slog.String("edition", s.File.Edition), slog.Any("languages", s.File.Languages), slog.String("resolution", s.File.Resolution))

	err = apply(ctx, s, beqClient, ha, req, cfg, "playback")

	playMu.Lock()
	ps := &playState{at: time.Now(), subject: s, mc: mc, req: *req, clip: event.KodiClip}
	lastPlay = ps
	playMu.Unlock()

	follow := cfg.KodiFollowSwitches && s.kodi != nil && s.kodiIndex >= 0
	if s.kodiWatch != nil && (follow || safetyNet(cfg)) {
		every, confirm := kodiPoll(cfg)
		o := kodi.WatchOptions{Start: s.kodiIndex, Tracks: len(plex.AudioTracks(&mc)), Every: every, Confirm: confirm,
			FollowSwitches: follow, OnSwitch: func(idx int) { reapply(ps, idx, false) }}
		if safetyNet(cfg) {
			// each callback acts only for the playback that started this watch, never a newer one
			o.OnResume = func(idx int) { reapply(ps, idx, true) }
			o.OnStop = func() { onKodiStop(ps) }
			o.OnPause = func() { onKodiPause(ps) }
		}
		watcher.StartWith(s.kodiWatch, o)
	}
	return err
}

// apply runs the rules for the subject and acts on the result
func apply(ctx context.Context, s Subject, beqClient *ezbeq.BeqClient, ha *homeassistant.HomeAssistantClient, req *models.BeqSearchRequest, cfg models.EZBEQConfig, source string) error {
	log := logger.GetLoggerFromContext(ctx)
	st := beqstore.Get()
	v, err := Evaluate(beqClient, st, cfg, s)
	v.Source = source
	if err != nil {
		log.Warn("BEQ selection failed", slog.String("title", s.Title), slog.Any("error", err))
		record(st, v)
		unload(log, beqClient, req)
		return err
	}
	log.Info("BEQ selection result", slog.String("title", s.Title), slog.String("status", string(v.Status)),
		slog.String("chosen", v.ChosenText), slog.String("why", v.Why))
	// the BEQ goes to ezBEQ first; saving the match record waits until after (it isn't needed to load)
	defer record(st, v)

	switch v.Status {
	case beq.StatusLoads, beq.StatusOverridden:
		req.Codec = models.CodecName(v.Codec)
		loaded, err := beqClient.LoadEntry(req, v.Chosen.ID, v.Chosen.Author, cfg.NormalInputGainDB, v.Chosen.Title)
		if err != nil {
			if strings.Contains(err.Error(), "Dry run") {
				log.Info(err.Error())
				return nil
			}
			unload(log, beqClient, req)
			return err
		}
		if loaded {
			notify(log, ha, cfg.NotifyOnLoad, loadedMsg(notifyName(s), v.ChosenText))
		}
	case beq.StatusHeld:
		unload(log, beqClient, req)
		// every play, as asked: the queue item stays until it's approved or blocked
		notify(log, ha, cfg.NotifyOnLoad, heldMsg)
	default: // no match, never
		if v.AltTrack != "" {
			if beqClient.IsProfileLoaded() {
				unload(log, beqClient, req)
			}
			notify(log, ha, cfg.NotifyOnLoad || cfg.NotifyOnUnLoad, altTrackMsg(v.AltTrack))
		} else if beqClient.IsProfileLoaded() {
			unload(log, beqClient, req)
			notify(log, ha, cfg.NotifyOnUnLoad, unloadedMsg(notifyName(s), v.Why))
		}
	}
	return nil
}

// notifyName: a movie with its year ("Fight Club (1999)"); a TV episode without one ("VisionQuest S01E01 · No Strings")
func notifyName(s Subject) string {
	if s.Kind == KindEpisode || s.Year <= 0 {
		return s.Title
	}
	return fmt.Sprintf("%s (%d)", s.Title, s.Year)
}

func loadedMsg(title, chosen string) string { return "BEQ loaded: " + title + " · " + chosen }

func unloadedMsg(title, why string) string { return "BEQ unloaded: " + title + " · " + why }

// altTrackMsg: no BEQ for the playing track, one for another track of the file
func altTrackMsg(alt string) string { return "BEQ available for " + alt }

// heldMsg: short on purpose; the Active page shows what's held and why
const heldMsg = "BEQ Held for Review"

// notify sends a Home Assistant notification when the matching setting (Notify On Load / On Unload) is on
func notify(log *slog.Logger, ha *homeassistant.HomeAssistantClient, enabled bool, msg string) {
	if !enabled || !config.IsHomeAssistantEnabled() || ha == nil {
		log.Info("BEQ notification (not sent)", slog.String("message", msg))
		return
	}
	if err := ha.SendNotification(msg); err != nil {
		log.Error("Error sending notification to HA", slog.Any("error", err))
	}
}

func unload(log *slog.Logger, c *ezbeq.BeqClient, req *models.BeqSearchRequest) {
	if c == nil || req == nil || !c.IsProfileLoaded() {
		return
	}
	if err := c.UnloadBeqProfile(req); err != nil {
		log.Error("Error unloading BEQ profile", slog.Any("error", err))
	}
}

// onTrackSwitch re-runs the selection for the new track of the title that is playing
func onTrackSwitch(idx int) {
	reapply(nil, idx, false)
}

// onKodiResume: Kodi is playing again after a pause and Plex sent no resume webhook; choose and load the BEQ again
// for the track Kodi is on (idx -1: Kodi's tracks don't map to Plex's, keep the track chosen at play)
func onKodiResume(idx int) {
	reapply(nil, idx, true)
}

// reapply chooses the BEQ again for a track switch or a resume Plex didn't report. want: the playback the watch
// was started for (nil = whatever is playing); a newer title playing by now is left alone.
func reapply(want *playState, idx int, resumed bool) {
	log := logger.GetLogger()
	playMu.Lock()
	p := lastPlay
	playMu.Unlock()
	if p == nil || (want != nil && p != want) {
		return
	}
	cfg := config.GetEZBeqConfig()
	tracks := plex.AudioTracks(&p.mc)
	s := p.subject
	source := "track switch"
	switch {
	case idx >= 0 && idx < len(tracks):
		describeTrack(&s, tracks[idx], true, cfg, context.Background())
		s.TrackFrom = "kodi (switched)"
		if resumed {
			s.TrackFrom = "kodi (resumed)"
		}
	case !resumed:
		return
	}
	if resumed {
		source = "kodi resume"
		log.Warn("Kodi is playing again but Plex sent no resume: choosing the BEQ again", slog.String("title", s.Title), slog.String("track", s.Track))
	} else {
		log.Info("Audio track switched in Kodi, choosing the BEQ again", slog.String("title", s.Title), slog.String("track", s.Track))
	}
	beqClient, err := ezbeq.NewClient()
	if err != nil {
		log.Error("ezBEQ client", slog.Any("error", err))
		return
	}
	ha, _ := homeassistant.NewClient()
	applyMu.Lock()
	defer applyMu.Unlock()
	playMu.Lock()
	stale := lastPlay != p
	playMu.Unlock()
	if stale {
		return // a new title started while this switch was being handled
	}
	req := p.req
	if err := apply(context.Background(), s, beqClient, ha, &req, cfg, source); err != nil {
		log.Error("BEQ after "+source, slog.Any("error", err))
	}
	playMu.Lock()
	if lastPlay == p {
		lastPlay.subject = s
		if resumed {
			lastPlay.paused = false
		}
	}
	playMu.Unlock()
}

// onKodiStop: Kodi has stopped playing and Plex sent no stop webhook; unload, as a stop would. want: the playback
// the watch was started for (nil = whatever is playing); if a newer title is playing by now, nothing happens.
func onKodiStop(want *playState) {
	log := logger.GetLogger()
	cfg := config.GetEZBeqConfig()
	beqClient, err := ezbeq.NewClient()
	if err != nil {
		log.Error("ezBEQ client", slog.Any("error", err))
		return
	}
	ha, _ := homeassistant.NewClient()
	applyMu.Lock()
	defer applyMu.Unlock()
	playMu.Lock()
	p := lastPlay
	if p == nil || (want != nil && p != want) {
		playMu.Unlock()
		return
	}
	lastPlay = nil
	playMu.Unlock()
	log.Warn("Kodi stopped but Plex sent no stop: unloading", slog.String("title", p.subject.Title))
	if beqClient.IsProfileLoaded() {
		req := p.req
		unload(log, beqClient, &req)
		notify(log, ha, cfg.NotifyOnUnLoad, unloadedMsg(notifyName(p.subject), "Kodi stopped"))
	}
}

// onKodiPause: Kodi is paused and Plex sent no pause webhook: unload, as a pause webhook would. The play state is
// kept, so Kodi playing again reloads the BEQ (OnResume).
func onKodiPause(want *playState) {
	log := logger.GetLogger()
	cfg := config.GetEZBeqConfig()
	beqClient, err := ezbeq.NewClient()
	if err != nil {
		log.Error("ezBEQ client", slog.Any("error", err))
		return
	}
	ha, _ := homeassistant.NewClient()
	applyMu.Lock()
	defer applyMu.Unlock()
	playMu.Lock()
	p := lastPlay
	playMu.Unlock()
	if p == nil || (want != nil && p != want) {
		return
	}
	playMu.Lock()
	already := p.paused
	p.paused = true
	playMu.Unlock()
	if already {
		return // already unloaded for this pause (Kodi's notification came first)
	}
	log.Warn("Kodi paused but Plex sent no pause: unloading", slog.String("title", p.subject.Title))
	if beqClient.IsProfileLoaded() {
		req := p.req
		unload(log, beqClient, &req)
		notify(log, ha, cfg.NotifyOnUnLoad, unloadedMsg(notifyName(p.subject), "Kodi paused"))
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func firstPositive(v ...int) int {
	for _, x := range v {
		if x > 0 {
			return x
		}
	}
	return 0
}
