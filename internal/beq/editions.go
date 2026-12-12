package beq

import (
	"regexp"
	"sort"
	"strings"
)

// Edition labels.
//
// The catalogue's edition field (and sometimes the note) mixes cut names ("Theatrical Cut", "Director's Cut"),
// abbreviations ("DC+SE+TC"), several cuts in one entry ("Extended / Theatrical"), and words that are not cuts:
// resolutions ("UHD", "2160p"), disc types ("Blu-ray", "DVD"), publishers ("Criterion"), streaming sources and
// language tracks. A label is split into parts (one per cut it covers); each part is a set of "hard" cut words.
// Resolution and the other non-cut words are kept as "soft" words: they never block a match, they only break ties.
//
// Abbreviations and typos are limited to the ones actually found in the catalogue (Dec 2026 read-through).

var aliases = map[string]string{
	"tc": "theatrical", "theratrical": "theatrical",
	"dc": "directors", "director": "directors",
	"se": "special",
	"ec": "extended",
	"uc": "unrated", "ur": "unrated", "uncut": "unrated", "uncensored": "unrated",
	"hk": "hongkong",
	"en": "english",
}

// words that say nothing about the cut
var ignored = setOf(`cut cuts edition editions version versions the project release collection collectors collector s
	lpcm audio dolby surround track native mixed language warning ai revision part i ii 50i only`)

// resolution words: never a cut; compared with the file's real resolution (rung 2)
var (
	resUHD = setOf(`uhd 4k 2160p`)
	resHD  = setOf(`1080p`)
)

// disc types, publishers, packaging and sources: tie-break only
var softWords = setOf(`blu ray bluray dvd laserdisc 3d limited imax criterion arrow a24 amazon streaming movies anywhere
	diamond luxe`)

// language words: the catalogue's language field (checked by the language filter) is what counts, so in a label
// they are soft, unless the label names a cut in that language ("Japanese Cut")
var languageWords = setOf(`english japanese cantonese mandarin korean hindi french spanish german italian russian`)

// region words that are always a cut: a regional disc can have a different mix
var regionWords = setOf(`russian german us uk hongkong international`)

// labels that apply to every cut
var wildcards = []string{"both cuts", "all cuts", "all versions", "any cut"}

var (
	partSplit   = regexp.MustCompile(`\+|/|\||,|&|\band\b`)
	wordRe      = regexp.MustCompile(`[a-z0-9]+`)
	abbrevDot   = regexp.MustCompile(`([a-z])\.`)
	discNumber  = regexp.MustCompile(`\bdis[ck]\s*-?\s*(\d)`)
	directorsRe = regexp.MustCompile(`director'?s'?`)
	ordinalRe   = regexp.MustCompile(`^\d+(st|nd|rd|th)$`)
)

func setOf(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

func tidy(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("’", "'", `"`, "'").Replace(s)
	s = directorsRe.ReplaceAllString(s, "directors")
	s = strings.NewReplacer("hong kong", "hongkong", "blu-ray", "bluray", "blu ray", "bluray").Replace(s)
	s = abbrevDot.ReplaceAllString(s, "$1")      // U.S. -> us, keeps 2.0
	s = discNumber.ReplaceAllString(s, "disc$1") // Disc 1 / Disk 2 -> disc1 / disc2: a separate edition
	s = strings.ReplaceAll(s, ">35hz", "35hz")   // The Thing's ">35Hz" entry is its own edition
	return s
}

// Label is a parsed edition label
type Label struct {
	Wildcard bool       // covers every cut
	Parts    [][]string // each part: sorted hard cut words
	Soft     map[string]bool
}

// Generic reports whether the label names no cut (blank, "UHD", "Blu-ray", ...)
func (l Label) Generic() bool { return !l.Wildcard && len(l.Parts) == 0 }

// Theatrical reports whether one part is exactly "theatrical"
func (l Label) Theatrical() bool {
	for _, p := range l.Parts {
		if len(p) == 1 && p[0] == "theatrical" {
			return true
		}
	}
	return false
}

// ParseLabel parses an edition label (a catalogue edition, or a file's edition)
func ParseLabel(s string) Label {
	s = tidy(s)
	l := Label{Soft: map[string]bool{}}
	for _, w := range wildcards {
		if strings.Contains(s, w) {
			l.Wildcard = true
			return l
		}
	}
	for _, p := range partSplit.Split(s, -1) {
		words := wordRe.FindAllString(p, -1)
		namesCut := false
		for _, w := range words {
			if w == "cut" {
				namesCut = true
			}
		}
		hard := map[string]bool{}
		for _, w := range words {
			if a, ok := aliases[w]; ok {
				w = a
			}
			switch {
			case ignored[w], len(w) == 1 && w[0] >= '0' && w[0] <= '9':
			case resUHD[w]:
				l.Soft["uhd"] = true
			case resHD[w]:
				l.Soft["1080p"] = true
			case softWords[w], ordinalRe.MatchString(w):
				l.Soft[w] = true
			case languageWords[w] && !regionWords[w] && !namesCut:
				l.Soft[w] = true
			default:
				hard[w] = true
			}
		}
		if len(hard) == 0 {
			continue
		}
		part := make([]string, 0, len(hard))
		for w := range hard {
			part = append(part, w)
		}
		sort.Strings(part)
		l.Parts = append(l.Parts, part)
	}
	return l
}

// FileCut returns the cut words of a file's edition; empty means a plain (theatrical) release
func FileCut(edition string) map[string]bool {
	l := ParseLabel(edition)
	words := map[string]bool{}
	for _, p := range l.Parts {
		for _, w := range p {
			words[w] = true
		}
	}
	if len(words) == 1 && words["theatrical"] {
		return map[string]bool{}
	}
	return words
}

// edition match kinds
const (
	editionNoMatch      = iota // a different cut: never loads
	editionBlankForEdit        // blank BEQ, file has an edition: held for review
	editionWildcard            // "Both cuts"
	editionMatch               // plain file + blank/theatrical BEQ, or the same cut
)

type editionFit struct {
	kind   int
	shared int // cut words shared with the file
	extra  int // cut words the BEQ has that the file doesn't
}

// fitEdition compares a BEQ label with the file's cut words
func fitEdition(l Label, file map[string]bool) editionFit {
	if l.Wildcard {
		return editionFit{kind: editionWildcard}
	}
	if len(file) == 0 {
		// plain file: a blank label and "Theatrical" count the same (author order decides between them)
		if l.Generic() || l.Theatrical() {
			return editionFit{kind: editionMatch}
		}
		return editionFit{kind: editionNoMatch}
	}
	if l.Generic() {
		return editionFit{kind: editionBlankForEdit}
	}
	best := editionFit{kind: editionNoMatch}
	for _, p := range l.Parts {
		shared, extra := 0, 0
		for _, w := range p {
			if file[w] {
				shared++
			} else {
				extra++
			}
		}
		if shared == 0 {
			continue
		}
		f := editionFit{kind: editionMatch, shared: shared, extra: extra}
		if best.kind == editionNoMatch || f.shared > best.shared || (f.shared == best.shared && f.extra < best.extra) {
			best = f
		}
	}
	return best
}

// joinCut gives a file's cut words as a label, for relabel fixes and messages
func joinCut(words map[string]bool) string {
	out := make([]string, 0, len(words))
	for w := range words {
		out = append(out, w)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}
