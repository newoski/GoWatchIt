package beqflow

import (
	"context"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/kodi"
	"github.com/iloveicedgreentea/go-plex/models"
)

// Kodi clips: files Kodi plays straight from a share, outside Plex (bass test samples cut from the library's own
// files). A file inside one of the clip folders (setting "Clip Folders", default _Samples), or whose name starts
// with _BEQ_, loads the BEQ its film uses: the film is the "Title (Year)" in the file name, with an optional
// {edition-...} tag when the library has several versions. The film's current decision (override included) is
// used, and Kodi stopping unloads it (the Kodi backstop).

// clipPath: Kodi's file as a plain path (URL forms unescaped)
func clipPath(file string) string {
	k := strings.TrimSpace(file)
	if l := strings.ToLower(k); strings.HasPrefix(l, "plugin://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		if i := strings.IndexAny(k, "?#"); i >= 0 {
			k = k[:i]
		}
		if u, err := url.PathUnescape(k); err == nil {
			k = u
		}
	}
	return k
}

// isKodiClip: is the file Kodi plays a clip by the clip folders setting or the _BEQ_ name prefix?
func isKodiClip(file, folders string) bool {
	p := clipPath(file)
	b := baseName(p)
	if b == "" || !mediaExt.MatchString(strings.ToLower(b)) {
		return false
	}
	if strings.HasPrefix(strings.ToLower(b), "_beq_") {
		return true
	}
	segs := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
	if len(segs) > 0 {
		segs = segs[:len(segs)-1] // folders only, not the file name
	}
	for _, f := range strings.Split(folders, ",") {
		f = strings.Trim(strings.TrimSpace(f), `/\`)
		if f == "" {
			continue
		}
		for _, s := range segs {
			if strings.EqualFold(s, f) {
				return true
			}
		}
	}
	return false
}

var (
	clipTitleYear    = regexp.MustCompile(`^(.*?)[\s._-]*\((\d{4})\)`)
	clipEdition      = regexp.MustCompile(`(?i)\{edition-([^}]+)\}`)
	clipNumbering    = regexp.MustCompile(`^\d{1,4}\s*[-.)]\s+`)
	clipLeadTag      = regexp.MustCompile(`(?i)^(\d{1,4}|\d+(\.\d+)?(\s*-\s*\d+(\.\d+)?)?\s*hz)$`)
	clipParenEdition = regexp.MustCompile(`^\s*\(([^()]*[A-Za-z][^()]*)\)`)
)

// parseClipName reads "Title (Year)" and an optional {edition-...} from a clip's file name:
// "_BEQ_ 02 - Project Hail Mary (2026) - 1h49m54s - boom.mkv" -> Project Hail Mary, 2026
func parseClipName(name string) (title string, year int, edition string, ok bool) {
	b := strings.TrimSpace(name)
	if strings.HasPrefix(strings.ToLower(b), "_beq_") {
		b = strings.TrimSpace(b[len("_beq_"):])
	}
	b = clipNumbering.ReplaceAllString(b, "")
	if m := clipEdition.FindStringSubmatch(b); m != nil {
		edition = strings.TrimSpace(m[1])
	}
	m := clipTitleYear.FindStringSubmatch(b)
	if m == nil {
		return "", 0, edition, false
	}
	if edition == "" {
		// "Batman v Superman Dawn of Justice (2016) (Ultimate Edition)": a bracket right after the year names the edition
		if e := clipParenEdition.FindStringSubmatch(b[len(m[0]):]); e != nil {
			edition = strings.TrimSpace(e[1])
		}
	}
	title = strings.TrimSpace(m[1])
	// leading tags before the title: numbering and a band ("07 - 40-50Hz - Midway (2019)")
	for {
		parts := strings.SplitN(title, " - ", 2)
		if len(parts) < 2 || !clipLeadTag.MatchString(strings.TrimSpace(parts[0])) {
			break
		}
		title = strings.TrimSpace(parts[1])
	}
	title = strings.TrimSpace(strings.NewReplacer(".", " ", "_", " ").Replace(title))
	year, _ = strconv.Atoi(m[2])
	return title, year, edition, title != "" && year > 0
}

// clipNorm: letters and digits only, lower case, so "Mission: Impossible - Fallout" matches "Mission Impossible - Fallout"
func clipNorm(t string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(t) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// pickFilm chooses the film for a clip from the library's items: same title, year (exact, else one off), and
// edition: the version tagged with it, or without a tag the version that has none
func pickFilm(items []fileItem, title string, year int, edition string) (fileItem, bool) {
	nt := clipNorm(title)
	if nt == "" {
		return fileItem{}, false
	}
	// a film is known by its Plex title and by the "Title (Year)" its file name starts with (the samples are named
	// after the files: "13 Hours The Secret Soldiers of Benghazi (2016)" is Plex's "13 Hours")
	type known struct {
		it    fileItem
		names []string
		year  int
	}
	var movies []known
	for _, it := range items {
		if it.Kind != KindMovie {
			continue
		}
		k := known{it: it, names: []string{clipNorm(it.Title)}, year: it.Year}
		if t, y, _, ok := parseClipName(it.FileName); ok {
			k.names = append(k.names, clipNorm(t))
			if k.year == 0 {
				k.year = y
			}
		}
		movies = append(movies, k)
	}
	has := func(k known, match func(string) bool) bool {
		for _, n := range k.names {
			if n != "" && match(n) {
				return true
			}
		}
		return false
	}
	var cands []fileItem
	for _, off := range []int{0, 1, -1} {
		for _, k := range movies {
			if k.year == year+off && has(k, func(n string) bool { return n == nt }) {
				cands = append(cands, k.it)
			}
		}
		if len(cands) > 0 {
			break
		}
	}
	if len(cands) == 0 {
		// a shortened title ("Furiosa" for "Furiosa: A Mad Max Saga"): only when exactly one film of that year starts with it
		seen := map[string]bool{}
		for _, k := range movies {
			if k.year == year && has(k, func(n string) bool { return strings.HasPrefix(n, nt) }) {
				cands = append(cands, k.it)
				seen[clipNorm(k.it.Title)] = true
			}
		}
		if len(seen) != 1 {
			return fileItem{}, false
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].FileName < cands[j].FileName })
	tagOf := func(it fileItem) string {
		if m := clipEdition.FindStringSubmatch(it.FileName); m != nil {
			return clipNorm(m[1])
		}
		return ""
	}
	want := clipNorm(edition)
	for _, it := range cands {
		if tagOf(it) == want {
			return it, true
		}
	}
	if want != "" {
		return fileItem{}, false // asked for an edition the library doesn't have
	}
	return cands[0], true
}

// clipEvent turns a Kodi clip into a play event for its film
func clipEvent(st *beqstore.Store, file, host string) (models.Event, bool) {
	title, year, edition, ok := parseClipName(baseName(clipPath(file)))
	if !ok || st == nil {
		return models.Event{}, false
	}
	files.mu.Lock()
	if files.items == nil || time.Since(files.built) >= time.Minute {
		files.rebuild(st)
	}
	items := files.items
	files.mu.Unlock()
	it, ok := pickFilm(items, title, year, edition)
	for t := title; !ok; {
		// other leading tags ("Reference - Midway (2019)"): try without each, but keep titles with dashes whole first
		parts := strings.SplitN(t, " - ", 2)
		if len(parts) < 2 {
			return models.Event{}, false
		}
		t = strings.TrimSpace(parts[1])
		it, ok = pickFilm(items, t, year, edition)
	}
	return models.Event{Action: models.ActionPlay, EventType: models.EventTypePlex, PlayerIP: host, FastStart: true,
		KodiClip: true, KodiFile: file,
		Metadata: models.Metadata{Key: "/library/metadata/" + it.RatingKey, Title: it.Title, Year: it.Year, Type: models.MediaTypeMovie}}, true
}

type clipFileKey struct{}

// withClipFile: Kodi plays this clip of the title being described, so Kodi's answer about it counts (its tracks
// are the film's, cut losslessly)
func withClipFile(ctx context.Context, file string) context.Context {
	return context.WithValue(ctx, clipFileKey{}, file)
}

func clipPlaying(ctx context.Context, kodiFile string) bool {
	f, _ := ctx.Value(clipFileKey{}).(string)
	return f != "" && f == kodiFile
}

// clipNote acts on Kodi's pause, resume and stop notifications straight away while a clip plays. A clip isn't in
// Plex, so no Plex webhook will ever come and there's nothing to wait for (a Plex title keeps following Plex's
// webhooks, with the Kodi backstop behind them).
func clipNote(note string) {
	playMu.Lock()
	ps := lastPlay
	clip, paused := ps != nil && ps.clip, ps != nil && ps.paused
	playMu.Unlock()
	if !clip {
		return
	}
	switch note {
	case kodi.NoteStop:
		onKodiStop(ps)
		StopWatching()
	case kodi.NotePause:
		if !paused {
			watcher.SetPaused(true) // the watch then reports a resume, not a pause, if a notification is missed
			onKodiPause(ps)
		}
	case kodi.NoteResume:
		if paused {
			watcher.SetPaused(false)
			reapply(ps, ps.subject.kodiIndex, true)
		}
	}
}
