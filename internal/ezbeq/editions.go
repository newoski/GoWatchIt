package ezbeq

import (
	"regexp"
	"sort"
	"strings"

	"github.com/iloveicedgreentea/go-plex/models"
)

// Edition matching.
//
// The BEQ catalogue's "edition" field mixes cut names ("Theatrical Cut", "Director's Cut"), abbreviations
// ("DC+SE+TC", "EX"), several cuts in one entry ("Extended / Theatrical", "Unrated & Extended") and things that
// are not cuts at all: sources and formats ("UHD", "Blu-ray", "2160p", "DVD", "German Blu-Ray"), languages and
// notes. Both the BEQ edition and the file's edition are turned into sets of cut words, ignoring the non-cut
// words, and compared. Built from a read-through of all 113 distinct edition strings in the catalogue (Dec 2026).

var editionAliases = map[string]string{
	"tc": "theatrical", "theratrical": "theatrical",
	"dc": "directors", "director": "directors",
	"se": "special",
	"ex": "extended", "ec": "extended", "ext": "extended",
	"ur": "unrated", "uncut": "unrated", "uncensored": "unrated",
	"uc": "ultimate",
	"cr": "criterion",
	"hk": "hongkong",
}

// words that say nothing about the cut: generic words, sources/formats, languages/regions, notes
var editionIgnored = setOf(`cut cuts edition editions version the project release collection collectors collector s
	uhd blu ray bluray 2160p 1080p 720p 4k hd sd dvd laserdisc lpcm hdr dv 0 1 2 3 4 5 6 7 8 9 disc disk 3d 50i
	english en language track native mixed cantonese mandarin german russian us uk
	dolby surround audio atmos a24 arrow amazon streaming movies anywhere
	warning ai revision 35hz part i ii`)

// BEQ editions that apply to every cut
var editionWildcards = []string{"both cuts", "all cuts", "all versions", "any cut"}

var (
	editionSplit = regexp.MustCompile(`\+|/|\||,|&|\band\b`)
	editionWord  = regexp.MustCompile(`[a-z0-9]+`)
	// dots in abbreviations like "U.S." (but not in "2.0")
	abbreviationDot = regexp.MustCompile(`([a-z])\.`)
)

func setOf(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// editionParts splits an edition string into its cuts, each a sorted set of cut words.
// "DC+SE+TC" -> [[directors] [special] [theatrical]], "UHD" -> [], "Unrated Extended Cut" -> [[extended unrated]].
func editionParts(s string) (parts [][]string, wildcard bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, w := range editionWildcards {
		if strings.Contains(s, w) {
			return nil, true
		}
	}
	r := strings.NewReplacer("director's", "directors", "director’s", "directors", `director"s`, "directors",
		"hong kong", "hongkong")
	s = abbreviationDot.ReplaceAllString(r.Replace(s), "$1")
	for _, p := range editionSplit.Split(s, -1) {
		set := map[string]bool{}
		for _, w := range editionWord.FindAllString(p, -1) {
			if a, ok := editionAliases[w]; ok {
				w = a
			}
			if !editionIgnored[w] {
				set[w] = true
			}
		}
		if len(set) == 0 {
			continue
		}
		words := make([]string, 0, len(set))
		for w := range set {
			words = append(words, w)
		}
		sort.Strings(words)
		parts = append(parts, words)
	}
	return parts, false
}

// fileEditionWords returns the cut words of the file's edition; empty means a regular (theatrical) release
func fileEditionWords(edition models.Edition) map[string]bool {
	switch edition {
	case "", models.EditionNone, models.EditionUnknown:
		return nil
	}
	parts, _ := editionParts(string(edition))
	words := map[string]bool{}
	for _, p := range parts {
		for _, w := range p {
			words[w] = true
		}
	}
	// a file marked "Theatrical" is a regular release
	if len(words) == 1 && words["theatrical"] {
		return nil
	}
	return words
}

// edition match scores
const (
	editionReject  = -1 // never load
	editionLoose   = 0  // only as a last resort, and only with Loose Edition Matching on
	editionGeneric = 5  // BEQ says nothing about the cut (or covers all cuts)
	editionExact   = 10 // same cut; +1 per shared cut word
)

// editionScore rates how well a catalogue entry's edition fits the file's edition. Higher is better; negative
// means don't load it. A file with an edition takes an entry for that cut, else a generic entry, never another
// cut. A regular file takes a generic or theatrical entry; another cut only with Loose Edition Matching on.
func editionScore(beqEdition string, edition models.Edition, loose bool) int {
	file := fileEditionWords(edition)
	parts, wildcard := editionParts(beqEdition)
	if wildcard || len(parts) == 0 {
		return editionGeneric
	}
	if len(file) == 0 {
		for _, p := range parts {
			if len(p) == 1 && p[0] == "theatrical" {
				return editionExact
			}
		}
		if loose {
			return editionLoose
		}
		return editionReject
	}
	best := 0
	for _, p := range parts {
		n := 0
		for _, w := range p {
			if file[w] {
				n++
			}
		}
		if n > best {
			best = n
		}
	}
	if best == 0 {
		return editionReject
	}
	return editionExact + best
}
