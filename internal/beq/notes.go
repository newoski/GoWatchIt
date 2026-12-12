package beq

import (
	"regexp"
	"strconv"
	"strings"
)

// Author notes and warnings.
//
// A warning on a BEQ means it never loads on its own: it is held in the review queue until approved. Some
// warnings only restate something the rules already enforce; those are grouped into categories that can be
// approved once, with a switch, instead of one by one:
//   - resolution: "UHD ONLY", "BLU-RAY ONLY", "DO NOT USE ON BLU-RAY" (the file's resolution is checked)
//   - codec:      "This is ONLY for the Atmos track" (the codec check already requires the right track)
// Episode notes on TV BEQs ("Episodes 1-11 Only", "All Episodes Except Episode 2", "Episode 11 ... do NOT apply")
// are applied as episode rules. A blank warning is no warning.

// WarningCategory of a warning
type WarningCategory string

const (
	WarnNone       WarningCategory = ""
	WarnResolution WarningCategory = "resolution"
	WarnCodec      WarningCategory = "codec"
	WarnEpisode    WarningCategory = "episode"
	WarnOther      WarningCategory = "other"
)

var (
	onlyUHD       = regexp.MustCompile(`(?i)\b(uhd|4k)( release| version| blu-?ray)?\s+only\b|do not use (on|with) blu-?ray`)
	onlyHD        = regexp.MustCompile(`(?i)(^|[^a-z])(blu-?ray|1080p)( release| version)?\s+only\b`)
	uhdOnlyPrefix = regexp.MustCompile(`(?i)\b(uhd|4k)\s+$`)
	// "This is ONLY for the Atmos track!!! If you use this BEQ with the DTS-HD track ..."
	codecOnly = regexp.MustCompile(`(?i)only (for|with|on) the (atmos|dts[-:]?x|dts-hd|truehd|dd\+?|lpcm|pcm)\b[^.!]*track`)

	episodesRange  = regexp.MustCompile(`(?i)episodes?\s+(\d+)\s*-\s*(\d+)\s+only`)
	episodesExcept = regexp.MustCompile(`(?i)all episodes except episodes?\s+(\d+)`)
	episodeNotThis = regexp.MustCompile(`(?i)episode\s+(\d+)\b.*?\bdo not apply`)

	aiCreated   = regexp.MustCompile(`(?i)\bai\b\s*(created|revision)|\bai\s*$`)
	versionNote = regexp.MustCompile(`(?i)\b(version\s*2|v2|updated|revised)\b`)
)

// resolutionOnly reports which resolution a text restricts the BEQ to: "uhd", "1080p" or ""
func resolutionOnly(text string) string {
	if onlyUHD.MatchString(text) {
		return "uhd"
	}
	for _, m := range onlyHD.FindAllStringIndex(text, -1) {
		// "UHD Blu-ray only" is UHD only, handled above
		if !uhdOnlyPrefix.MatchString(text[:m[0]+1]) {
			return "1080p"
		}
	}
	return ""
}

// warningText joins an entry's warnings, dropping blank ones
func warningText(e *Entry) string {
	parts := []string{}
	for _, w := range e.Warnings {
		if s := strings.TrimSpace(w); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " | ")
}

// categorize sorts a (non-blank) warning into a category
func categorize(w string) WarningCategory {
	switch {
	case strings.TrimSpace(w) == "":
		return WarnNone
	case resolutionOnly(w) != "" && !hasOtherRestriction(w):
		return WarnResolution
	case codecOnly.MatchString(w):
		return WarnCodec
	case episodesRange.MatchString(w), episodesExcept.MatchString(w), episodeNotThis.MatchString(w):
		return WarnEpisode
	default:
		return WarnOther
	}
}

// hasOtherRestriction: a resolution note that also restricts something the rules can't check
// ("DO NOT USE WITH BLU-RAY. Lossy Streamed Atmos only", "German UHD / BR only. DO NOT USE ON Well-Go Blu-Ray")
func hasOtherRestriction(w string) bool {
	return otherRestriction.MatchString(w)
}

// whole words only: "us" must not match "bonus" or "focus"
var otherRestriction = regexp.MustCompile(`(?i)stream|\b(german|well-?go|russian|uk|us|u\.s\.|seconds?|minutes?|first|after)\b`)

// episodeAllowed applies an episode note to an episode number
func episodeAllowed(w string, episode int) bool {
	if episode <= 0 {
		return true
	}
	if m := episodesRange.FindStringSubmatch(w); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		return episode >= a && episode <= b
	}
	if m := episodesExcept.FindStringSubmatch(w); m != nil {
		n, _ := strconv.Atoi(m[1])
		return episode != n
	}
	if m := episodeNotThis.FindStringSubmatch(w); m != nil {
		n, _ := strconv.Atoi(m[1])
		return episode != n
	}
	return true
}

// IsAICreated reports whether the author marked the BEQ as made by an AI tool
func IsAICreated(e *Entry) bool {
	return aiCreated.MatchString(e.Note) || aiCreated.MatchString(e.Edition)
}

func hasVersionNote(e *Entry) bool {
	return versionNote.MatchString(e.Note) || versionNote.MatchString(e.Edition)
}
