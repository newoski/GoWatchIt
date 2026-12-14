package beqflow

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
)

// QueueTitle is how the review queue names a title: "Band of Brothers · 101 · Currahee" for an episode,
// "Band of Brothers · Specials · Episode 3" for a season 0 special, the title itself for anything else
func QueueTitle(s Subject) string {
	if s.Kind != KindEpisode || strings.TrimSpace(s.Parent) == "" {
		return s.Title
	}
	parts := []string{strings.TrimSpace(s.Parent)}
	switch se, ep := s.File.Season, s.File.Episode; {
	case se == 0:
		parts = append(parts, "Specials")
	case ep > 0:
		parts = append(parts, fmt.Sprintf("%d%02d", se, ep))
	}
	name := episodeName(s)
	// Plex has no real name ("Episode 3", or just the show name): the file name usually does
	if placeholderName.MatchString(name) || punctOrCase.ReplaceAllString(strings.ToLower(name), "") == punctOrCase.ReplaceAllString(strings.ToLower(s.Parent), "") {
		if f := nameFromFile(s.FileName, s.File.Season, s.File.Episode); f != "" {
			name = f
		} else if !placeholderName.MatchString(name) {
			name = "" // only the show name, and the file has no episode name: leave it out
		}
	}
	if name = strings.TrimSpace(spaces.ReplaceAllString(name, " ")); name != "" {
		parts = append(parts, name)
	}
	return strings.Join(parts, " · ")
}

var (
	fileJunk        = regexp.MustCompile(`(?i)^(\d{3,4}p|web(-?dl|rip)?|blu-?ray|bdrip|dvdrip|remux|hdr(10)?|dv|dovi|uhd|sdtv|hdtv|x26[45]|h\.?26[45]|hevc|xvid|divx|dts(-?hd)?|truehd|atmos|e?ac3|ddp?(\d\.\d)?|aac|mp3|flac|ma|repack|proper|\d\.\d)$`)
	placeholderName = regexp.MustCompile(`(?i)^episode \d+$`)
	audioCodec      = regexp.MustCompile(`(?i)^(dts(-?hd)?|truehd|atmos|e?ac3|ddp?(\d\.\d)?|aac|mp3|flac|pcm|lpcm)$`)
)

// isJunk: a quality/codec word that ends the name ("BluRay-1080p" counts: any of its hyphen parts is one)
func isJunk(w string) bool {
	if fileJunk.MatchString(w) {
		return true
	}
	for _, part := range strings.Split(w, "-") {
		if part != "" && fileJunk.MatchString(part) {
			return true
		}
	}
	return false
}

// nameFromFile: the episode name in a file name after its episode tag ("VisionQuest.107.Immolation.WEB-DL.2160p.mkv"
// -> "Immolation"); "" when there's none
func nameFromFile(file string, season, episode int) string {
	base := file
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.LastIndex(base, "."); i > 0 {
		base = base[:i]
	}
	words := strings.FieldsFunc(base, func(r rune) bool { return r == '.' || r == '_' || r == ' ' })
	// SxxEyy, also inside a multi-episode tag (S09E23-E24 for episode 24)
	tags := []*regexp.Regexp{regexp.MustCompile(fmt.Sprintf(`(?i)^s0*%d(e\d+-?)*e0*%d(-?e?\d+)*$`, season, episode))}
	if season > 0 && episode > 0 {
		tags = append(tags, regexp.MustCompile(fmt.Sprintf(`^%d%02d$`, season, episode)), regexp.MustCompile(fmt.Sprintf(`(?i)^%dx0*%d$`, season, episode)))
	}
	for i, w := range words {
		hit := false
		for _, t := range tags {
			if t.MatchString(w) {
				hit = true
			}
		}
		if !hit {
			continue
		}
		var name []string
		rest := words[i+1:]
		for k, n := range rest {
			if isJunk(n) {
				break
			}
			// "Unknown" is a quality tag (it stands in for source and resolution) only when an audio codec follows
			// ("Unknown.AC3.2.0"); "Paths.Unknown.WEB-DL" is a name
			if strings.EqualFold(n, "unknown") && k+1 < len(rest) && audioCodec.MatchString(rest[k+1]) {
				break
			}
			if strings.HasSuffix(n, "-") && len(n) > 1 { // "Together-.The.Men" was "Together: The Men"
				n = strings.TrimSuffix(n, "-") + ":"
			}
			name = append(name, n)
		}
		for len(name) > 0 && name[len(name)-1] == "-" {
			name = name[:len(name)-1]
		}
		for len(name) > 0 && name[0] == "-" {
			name = name[1:]
		}
		return strings.Join(name, " ")
	}
	return ""
}

var (
	// separators, a "(2003)" year (Plex's show name often lacks it) and an SxxEyy tag at the start of a title
	leadingTag  = regexp.MustCompile(`(?i)^[\s:·\-–—]*(\((19|20)\d\d\))?[\s:·\-–—]*(s\d+\s*e\d+([\s\-]*e?\d+)*)?[\s:·\-–—]*`)
	spaces      = regexp.MustCompile(`\s{2,}`)
	punctOrCase = regexp.MustCompile(`[^a-z0-9]+`)
)

// episodeName: the episode's own name, without the show name and SxxEyy tag GoWatchIt puts in front
// ("Hawkeye S01E03 · Echoes" -> "Echoes", "Daredevil: Born Again: Optics" with show "Daredevil Born Again" -> "Optics")
func episodeName(s Subject) string {
	t := strings.TrimSpace(s.Title)
	parent := punctOrCase.ReplaceAllString(strings.ToLower(s.Parent), "")
	for i := 0; i < 2 && parent != ""; i++ { // the show name can appear twice ("Show S01E02 · Show: Name")
		t = leadingTag.ReplaceAllString(t, "")
		// drop a leading copy of the show name, comparing letters and digits only
		cut, seen := -1, ""
		for j, r := range t {
			if c := punctOrCase.ReplaceAllString(strings.ToLower(string(r)), ""); c != "" {
				seen += c
			}
			if seen == parent {
				cut = j + len(string(r))
				break
			}
			if !strings.HasPrefix(parent, seen) {
				break
			}
		}
		if cut < 0 {
			break
		}
		t = t[cut:]
	}
	t = strings.TrimSpace(leadingTag.ReplaceAllString(t, ""))
	if t == "" {
		return strings.TrimSpace(s.Title)
	}
	return t
}

// old hold and reason sentences ("cut") and their current wording ("edition")
var oldWording = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`Your file has no cut named; the only BEQ for its track is labelled "([^"]*)"\. Is your file that cut\?`),
		`Your file doesn't name an edition; the only BEQ for its track is for the "$1" edition. Is your file that edition?`},
	{regexp.MustCompile(`Blank BEQ \(no cut named\) and your file is (.*): use it for this cut\?`),
		`This BEQ doesn't name an edition, and your file is the $1 edition: use it for this edition?`},
	{regexp.MustCompile(`a different cut \(([^)]*)\)`), `a different edition ($1)`},
	{regexp.MustCompile(`^No BEQ for your track \(`), `No BEQ for this track (`},
	{regexp.MustCompile(`^Won on author order$`), `Author preference`},
	{regexp.MustCompile(`^Only BEQ for your track$`), `Only BEQ for this track`},
	{regexp.MustCompile(`^(?:P|p)inned by you$`), `Manual Override`},
	{regexp.MustCompile(`^You set this title to never load a BEQ$`), `BEQ disabled for this title`},
	{regexp.MustCompile(`^The author updated the BEQ you pinned: approve it again$`), `The author updated your Manual Override BEQ: approve it again`},
	{regexp.MustCompile(`^no TMDB id for this title in Plex$`), `Plex has no TMDB ID for this file`},
	{regexp.MustCompile(`\(labelled ([^)]*)\) differ by`), `(marked UHD) differ by`},
	{regexp.MustCompile(`(?i)("[^"]*\b(?:edition|cut|version|release)s?") edition\b`), `$1`},
	{regexp.MustCompile(`(?i)\bthe ([^.:?"]*\b(?:edition|cut|version|release)s?) edition\b`), `the $1`},
}

// the first wording of the "you have that edition as a separate file" reason
var ownedOld = regexp.MustCompile(`made for the ("[^"]*")(?: edition)?, which you have as a separate file \(([^)"]*)\)`)

// newWording rewrites the old "cut" sentences in a saved reason or hold text
func newWording(s string) string {
	for _, w := range oldWording {
		s = w.re.ReplaceAllString(s, w.repl)
	}
	return ownedOld.ReplaceAllStringFunc(s, func(m string) string {
		g := ownedOld.FindStringSubmatch(m)
		beqEd, own := strings.Trim(g[1], `"`), g[2]
		if punctOrCase.ReplaceAllString(strings.ToLower(beqEd), "") == punctOrCase.ReplaceAllString(strings.ToLower(own), "") {
			return fmt.Sprintf("made for the %s, which you have as a separate file", g[1])
		}
		return fmt.Sprintf("made for the %s, which you have as a separate file (%q)", g[1], own)
	})
}

// labelFormat is the version of the saved wording; bump it when labels or queue titles change, and the next start
// rewrites the saved records once
const labelFormat = "6" // 2: author · edition · codec, edition only when it matters; queue "Show · 101 · Name"; "edition" not "cut"
// 3: no "Extended Edition edition"; queue episode names from the file name when Plex has only the show name
// 4: also when Plex's name is a placeholder ("Episode 3"), e.g. season 0 specials
// 5: "No BEQ for this track (…)", "Author preference"
// 6: "Manual Override", "BEQ disabled for this title", "Only BEQ for this track", "Plex has no TMDB ID for this file"

// RefreshSaved rewrites the wording saved before the current label format: each match record's chosen label
// (and its BEQ list, which then carries GoWatchIt's labels), the review queue's titles and labels, and the labels
// saved with decisions, fixes and overrides. Runs once per format; nothing about what loads changes.
func RefreshSaved(st *beqstore.Store) {
	if st == nil || st.Meta("label_format") == labelFormat {
		return
	}
	log := logger.GetLogger()
	raws, err := st.Matches()
	if err != nil {
		log.Error("refreshing saved labels", slog.Any("error", err))
		return
	}
	subjects := map[string]MatchView{}
	n := 0
	for _, raw := range raws {
		var v MatchView
		if json.Unmarshal(raw, &v) != nil || v.Subject.TitleKey == "" {
			continue
		}
		if v.Chosen != nil {
			entries := make([]beq.Entry, 0, len(v.Candidates))
			for _, c := range v.Candidates {
				entries = append(entries, c.Entry)
			}
			v.ChosenText = v.Chosen.LabelAmong(entries)
		}
		v.Why = newWording(v.Why)
		if v.Held != nil && v.Held.Hold != nil {
			v.Held.Hold.Text = newWording(v.Held.Hold.Text)
		}
		for i := range v.Candidates {
			v.Candidates[i].Reason = newWording(v.Candidates[i].Reason)
			if h := v.Candidates[i].Hold; h != nil {
				h.Text = newWording(h.Text)
			}
		}
		subjects[v.Subject.TitleKey] = v
		if err := st.SaveMatch(v.Subject.TitleKey, v.Subject.RatingKey, v.Subject.Title, v.Subject.Year, v); err != nil {
			log.Error("refreshing saved labels", slog.Any("error", err))
			return
		}
		n++
	}
	// labels saved as text: the old "· blank ·" placeholder for a BEQ that names no edition
	if err := st.ReplaceInLabels(" · blank · ", " · "); err != nil {
		log.Error("refreshing saved labels", slog.Any("error", err))
		return
	}
	items, err := st.Queue("")
	if err != nil {
		log.Error("refreshing saved labels", slog.Any("error", err))
		return
	}
	q := 0
	for _, it := range items {
		title, label, text := it.Title, it.Label, newWording(it.Text)
		if v, ok := subjects[it.TitleKey]; ok {
			title = QueueTitle(v.Subject)
			if v.Held != nil && (v.Held.Entry.ID == it.EntryID || v.Held.Entry.Digest == it.Digest) {
				label = v.Held.Entry.Label()
			}
		}
		if title != it.Title || label != it.Label || text != it.Text {
			if err := st.SetQueueText(it.EntryID, it.Digest, it.TitleKey, title, label, text); err != nil {
				log.Error("refreshing saved labels", slog.Any("error", err))
				return
			}
			q++
		}
	}
	if err := st.SetMeta("label_format", labelFormat); err != nil {
		log.Error("refreshing saved labels", slog.Any("error", err))
		return
	}
	log.Info("Saved labels updated to the current wording", slog.Int("match_records", n), slog.Int("queue_items", q))
}
