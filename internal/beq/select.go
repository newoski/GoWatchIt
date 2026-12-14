package beq

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Select picks the BEQ for a file from the catalogue entries for its title.
//
// Filters (a candidate failing one never loads): placeholder without filters, blacklisted author, a fix that
// excludes it, a block by the user, codec, language, resolution-only notes, episode rules, edition.
// Holds (a candidate that would win waits for approval instead of loading): author warnings, AI-made BEQs,
// a blank BEQ for an edition file, and a tie the rules can't break.
// Ranking (higher rung first): hand-made over AI-made (when AI-made BEQs are held), episode, edition fit, resolution label, author order, most specific codec list,
// tie-break words, a "version 2" note. If the best candidate is held, nothing loads.
func Select(file File, entries []Entry, s Settings, d *Decisions) Result {
	if d == nil {
		d = &Decisions{}
	}
	d = d.remap(entries)
	if d.Override != nil && d.Override.Mode == OverrideNever {
		return Result{Status: StatusNever, Why: "BEQ disabled for this title", Candidates: listOnly(entries)}
	}
	entries = applyFixes(entries, d.Fixes)

	if d.Override != nil && d.Override.Mode == OverridePin {
		for i := range entries {
			e := entries[i]
			if e.ID != d.Override.EntryID {
				continue
			}
			c := Candidate{Entry: e, OK: true, Reason: "Manual Override"}
			if d.Override.Digest != "" && e.Digest != d.Override.Digest {
				c.Hold = &Hold{Kind: HoldPinUpdated, Text: "The author updated your Manual Override BEQ: approve it again"}
				return Result{Status: StatusHeld, Held: &c, Why: c.Hold.Text, Candidates: listOnly(entries)}
			}
			return Result{Status: StatusOverridden, Chosen: &c.Entry, Codec: pinnedCodec(file, e), Why: "Manual Override", Candidates: listOnly(entries)}
		}
		// the pinned entry is gone from the catalogue: fall back to the rules
	}

	// the exact codec first, then the alternatives (aliases like "DD+", or the original logic's guesses)
	codecs := []string{}
	for _, c := range append([]string{file.Codec}, file.CodecAlternatives...) {
		if strings.TrimSpace(c) != "" {
			codecs = append(codecs, c)
		}
	}
	var last Result
	for i, codec := range codecs {
		r := selectFor(file, codec, entries, s, d)
		r.Codec = codec
		if r.Status != StatusNoMatch || i == len(codecs)-1 {
			return r
		}
		last = r
	}
	if len(codecs) == 0 {
		return Result{Status: StatusNoMatch, Why: "The audio track's format is unknown", Candidates: listOnly(entries)}
	}
	return last
}

// pinnedCodec: the file's codec (or alternative) the pinned BEQ was made for, else the file's, else the BEQ's first
func pinnedCodec(f File, e Entry) string {
	for _, c := range append([]string{f.Codec}, f.CodecAlternatives...) {
		if strings.TrimSpace(c) != "" && hasCodec(e.AudioTypes, c) {
			return c
		}
	}
	for _, c := range append([]string{f.Codec}, f.CodecAlternatives...) {
		if strings.TrimSpace(c) != "" {
			return c
		}
	}
	if len(e.AudioTypes) > 0 {
		return e.AudioTypes[0]
	}
	return ""
}

func listOnly(entries []Entry) []Candidate {
	out := make([]Candidate, 0, len(entries))
	for _, e := range entries {
		out = append(out, Candidate{Entry: e})
	}
	return out
}

// applyFixes returns copies of the entries with the enabled fixes applied; excluded entries get no audio types
// so they fail the codec check, and keep a marker in the note for the reason
func applyFixes(entries []Entry, fixes []Fix) []Entry {
	out := make([]Entry, len(entries))
	copy(out, entries)
	for i := range out {
		out[i].AudioTypes = append([]string(nil), out[i].AudioTypes...)
		for _, f := range fixes {
			if !f.Enabled || f.EntryID != out[i].ID {
				continue
			}
			switch f.Kind {
			case FixRelabel:
				out[i].Edition = f.Value
			case FixExtraCodec:
				if !containsFold(out[i].AudioTypes, f.Value) {
					out[i].AudioTypes = append(out[i].AudioTypes, f.Value)
				}
			case FixExclude:
				out[i].Note = excludedMarker + out[i].Note
			case FixAlsoCut:
				// handled in judge (alsoCuts), the label stays as the author wrote it
			}
		}
	}
	return out
}

const excludedMarker = "\x00excluded\x00"

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(s)) {
			return true
		}
	}
	return false
}

// rank positions, higher is better
const (
	rkHand = iota
	rkEpisode
	rkEditionKind
	rkEditionShared
	rkEditionExtra
	rkRes
	rkTrustRes
	rkAuthor
	rkSpecific
	rkSoft
	rkVersion
	rkLen
	// rkResMatch sits after the rungs and is never compared: 1 marks a BEQ labelled for the file's resolution
	rkResMatch = rkLen
	// rkResBD (never compared): 1 marks a BEQ labelled Blu-ray on a 1080p file
	rkResBD = rkLen + 1
)

var rungNames = [rkLen]string{
	"hand-made", "episode", "edition", "edition", "edition", "resolution label", "disc preference", "author order",
	"most specific codec list", "tie-break words", "version note",
}

func selectFor(file File, codec string, entries []Entry, s Settings, d *Decisions) Result {
	fileCut := FileCut(file.Edition)
	fileSoft := ParseLabel(fileSoftText(file)).Soft
	order := normList(s.AuthorOrder)
	black := normList(s.Blacklist)
	langs := file.Languages
	if len(langs) == 0 {
		// unknown track language: prefer the assumed language's BEQs (English) if there are any for this codec
		assume := strings.TrimSpace(s.UnknownLanguage)
		if assume == "" {
			assume = "English"
		}
		for _, e := range entries {
			if hasCodec(e.AudioTypes, codec) && strings.EqualFold(e.lang(), assume) {
				langs = []string{e.lang()}
				break
			}
		}
	}

	cands := make([]Candidate, 0, len(entries))
	for _, e := range entries {
		c := Candidate{Entry: e}
		c.Reason, c.OK, c.Hold, c.Rank = judge(&c.Entry, file, codec, fileCut, fileSoft, langs, order, black, s, d)
		cands = append(cands, c)
	}

	ok := []*Candidate{}
	for i := range cands {
		if cands[i].OK {
			ok = append(ok, &cands[i])
		}
	}
	if len(ok) == 0 {
		return Result{Status: StatusNoMatch, Why: noMatchWhy(codec, cands), Candidates: cands}
	}
	sort.SliceStable(ok, func(i, j int) bool { return greater(ok[i].Rank, ok[j].Rank) })
	best := ok[0]

	// who lost, and on which rung
	for _, c := range ok[1:] {
		c.Reason = "lost on " + rungNames[firstDiff(best.Rank, c.Rank)]
	}

	// a tie the rules can't break
	ties := []Entry{}
	for _, c := range ok[1:] {
		if equal(c.Rank, best.Rank) {
			ties = append(ties, c.Entry)
		}
	}
	if len(ties) > 0 && sameFilters(best.Entry, ties) {
		// the tied BEQs are the same filters under different labels (e.g. one author's "Director's Cut" and
		// "DC+SE+TC"): not a real choice, so the first one loads
		for _, c := range ok[1:] {
			if equal(c.Rank, best.Rank) {
				c.Reason = "same filters as the chosen BEQ"
			}
		}
		ties = nil
	}
	if len(ties) > 0 {
		pick, decided := tieDecision(best, ok, d)
		if !decided {
			all := append([]Entry{best.Entry}, ties...)
			best.Hold = &Hold{Kind: HoldTie, Text: fmt.Sprintf("%d BEQs tie on every rule: pick one", len(all))}
			best.Reason = "tied"
			for _, c := range ok[1:] {
				if equal(c.Rank, best.Rank) {
					c.Reason = "tied"
				}
			}
			return Result{Status: StatusHeld, Held: best, Ties: all, Why: best.Hold.Text, Candidates: cands}
		}
		best = pick
	}

	if best.Hold != nil {
		return Result{Status: StatusHeld, Held: best, Why: best.Hold.Text, Candidates: cands}
	}
	if r, held := curveSafeguard(best, ok, d, cands, file); held {
		return r
	}
	best.Reason = "chosen"
	chosen := best.Entry
	return Result{Status: StatusLoads, Chosen: &chosen, Why: winWhy(best, ok), Candidates: cands}
}

// curveSafeguard: a blank BEQ won on author order over one labelled for the file's resolution (UHD on a 4K file)
// that got just as far; if their curves differ by more than curveGapLimit, the UHD disc may have a different mix,
// so the pair is held as a pick-one in the review queue (once picked, the pick loads)
func curveSafeguard(best *Candidate, ok []*Candidate, d *Decisions, cands []Candidate, file File) (Result, bool) {
	if best.Rank[rkResMatch] == 1 {
		return Result{}, false
	}
	var rival *Candidate
	for _, c := range ok[1:] {
		if c.Rank[rkResMatch] != 1 || c.Hold != nil || firstDiff(best.Rank, c.Rank) < rkAuthor {
			continue // only a UHD-labelled BEQ that lost on author order or later, and isn't held itself
		}
		rival = c
		break
	}
	if rival == nil {
		return Result{}, false
	}
	gap, measured := curveGap(best.Entry, rival.Entry)
	if !measured || gap <= curveGapLimit {
		return Result{}, false
	}
	for _, c := range []*Candidate{best, rival} {
		if x, found := d.decision(&c.Entry); found && x.Approved {
			if c == rival {
				return Result{Status: StatusLoads, Chosen: &rival.Entry, Why: "Picked by you", Candidates: cands}, true
			}
			return Result{}, false
		}
	}
	w := resWord(file)
	kind := HoldUHDMix
	if file.Resolution == "1080p" {
		kind = HoldBDMix
	}
	best.Hold = &Hold{Kind: kind, Text: fmt.Sprintf("%s (author order) and %s (marked %s) differ by %.0f dB below 100 Hz; the %s disc may have a different mix: pick one",
		best.Entry.Author, rival.Entry.Author, w, gap, w)}
	best.Reason, rival.Reason = "pick one: curves differ", "pick one: curves differ"
	return Result{Status: StatusHeld, Held: best, Ties: []Entry{best.Entry, rival.Entry}, Why: best.Hold.Text, Candidates: cands}, true
}

// isBluRay: the candidate is marked for Blu-ray (set on the rank by judge: rkResMatch with a 1080p file)
func isBluRay(c *Candidate) bool { return c.Rank[rkResBD] == 1 }

func resWord(f File) string {
	if f.Resolution == "1080p" {
		return "Blu-ray"
	}
	return "UHD"
}

// sameFilters: every one of the others has exactly the same filters as e (unknown filters never count as the same)
func sameFilters(e Entry, others []Entry) bool {
	a, ok := filterKey(e)
	if !ok {
		return false
	}
	for _, o := range others {
		if b, ok := filterKey(o); !ok || b != a {
			return false
		}
	}
	return true
}

// filterKey: the entry's filters as comparable text (type, frequency, gain, Q of each, in order)
func filterKey(e Entry) (string, bool) {
	if len(e.Filters) == 0 {
		return "", false
	}
	var b strings.Builder
	for _, raw := range e.Filters {
		var f filterJSON
		if err := json.Unmarshal(raw, &f); err != nil {
			return "", false
		}
		fmt.Fprintf(&b, "%s/%g/%g/%g;", strings.ToLower(f.Type), f.Freq, f.Gain, f.Q)
	}
	return b.String(), true
}

// noteResolution: "UHD" or "Blu-ray" written in a BEQ's note ("Ultra HD Blu-ray™" is UHD), as "uhd" / "1080p"
func noteResolution(note string) string {
	switch {
	case noteUHD.MatchString(note):
		return "uhd"
	case noteBD.MatchString(note):
		return "1080p"
	}
	return ""
}

var (
	noteUHD = regexp.MustCompile(`(?i)\b(uhd|ultra[ -]?hd|4k|2160p)\b`)
	noteBD  = regexp.MustCompile(`(?i)\b(blu-?ray|bd|1080p)\b`)
)

// tieDecision: the user may already have picked one of the tied BEQs (an approval of a tie hold)
func tieDecision(best *Candidate, ok []*Candidate, d *Decisions) (*Candidate, bool) {
	for _, c := range ok {
		if !equal(c.Rank, best.Rank) {
			continue
		}
		if x, found := d.decision(&c.Entry); found && x.Approved {
			return c, true
		}
	}
	return nil, false
}

func fileSoftText(f File) string {
	return f.Edition + " " + f.FileName
}

func normList(l []string) []string {
	out := []string{}
	for _, a := range l {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && a != "none" {
			out = append(out, a)
		}
	}
	return out
}

func authorRank(author string, order []string) int {
	a := strings.ToLower(strings.TrimSpace(author))
	for i, p := range order {
		if p == a {
			return i
		}
	}
	return len(order)
}

// judge applies the filters and holds to one entry and computes its rank
func judge(e *Entry, file File, codec string, fileCut, fileSoft map[string]bool, langs, order, black []string,
	s Settings, d *Decisions,
) (reason string, ok bool, hold *Hold, rank []int) {
	if strings.HasPrefix(e.Note, excludedMarker) {
		e.Note = strings.TrimPrefix(e.Note, excludedMarker)
		return "excluded by a fix", false, nil, nil
	}
	if e.Filters != nil && len(e.Filters) == 0 {
		return "placeholder without filters", false, nil, nil
	}
	if containsFold(black, e.Author) {
		return "author is blacklisted", false, nil, nil
	}
	dec, decided := d.decision(e)
	if decided && !dec.Approved {
		return "blocked by you", false, nil, nil
	}
	if dg, ok := d.TitleBlocks[e.ID]; ok && dg == e.Digest {
		return "blocked by you for this file", false, nil, nil
	}
	if codec == "" || !hasCodec(e.AudioTypes, codec) {
		return fmt.Sprintf("made for %s; your track is %s", strings.Join(e.AudioTypes, "/"), orUnknown(codec)), false, nil, nil
	}
	if len(langs) > 0 && !containsFold(langs, e.lang()) {
		return fmt.Sprintf("made for the %s track; yours is %s", e.lang(), strings.Join(langs, "/")), false, nil, nil
	}

	// TV: season and episode
	episodeRank := 0
	special, specialFor := false, "" // a season 0 special and a BEQ not made for season 0: offered for review
	switch {
	case file.Special:
		sn, seasonEps, ok := parseSeason(e.Season)
		switch {
		case e.Season != "" && ok && sn == 0:
			var why string
			if episodeRank, why = episodeFit(e, seasonEps, file.Episode); why != "" {
				return why, false, nil, nil
			}
			episodeRank++ // made for season 0 beats a whole-series BEQ (which waits for review) whatever the author order
		case e.Season != "" && ok && (len(seasonEps) > 0 || len(parseEpisodes(e.Episodes)) > 0):
			return fmt.Sprintf("made for episodes of season %d; this is a season 0 special", sn), false, nil, nil
		default:
			// a whole-series BEQ, or one for all of another season: offered for review, never loaded on its own
			special, specialFor = true, "the whole series"
			if e.Season != "" && ok {
				specialFor = fmt.Sprintf("season %d", sn)
			}
		}
	case file.Season > 0 && e.Season != "":
		sn, seasonEps, ok := parseSeason(e.Season)
		if ok && sn != file.Season {
			return fmt.Sprintf("made for season %d", sn), false, nil, nil
		}
		var why string
		if episodeRank, why = episodeFit(e, seasonEps, file.Episode); why != "" {
			return why, false, nil, nil
		}
	}

	label := ParseLabel(e.Edition)
	warn := warningText(e)

	// resolution: an "only" note restricts it, and counts as its resolution label
	resLabel := ""
	switch {
	case label.Soft["uhd"]:
		resLabel = "uhd"
	case label.Soft["1080p"]:
		resLabel = "1080p"
	default:
		resLabel = noteResolution(e.Note)
	}
	if only := resolutionOnly(e.Edition + " | " + e.Note + " | " + warn); only != "" {
		if file.Resolution != "" && only != file.Resolution {
			return fmt.Sprintf("%s only; your file is %s", only, file.Resolution), false, nil, nil
		}
		resLabel = only
	}

	// episode notes on TV BEQs
	if warn != "" && categorize(warn) == WarnEpisode && !episodeAllowed(warn, file.Episode) {
		return "the author says not to use it for this episode", false, nil, nil
	}

	fit := fitEdition(label, fileCut)
	// "also good for" cuts: a user fix (from approving a blank BEQ for a cut, or added by hand), or the BEQ thread
	confirmed := false
	for _, c := range alsoCuts(d, e.ID) {
		if f := fitEdition(ParseLabel(c), fileCut); f.kind == editionMatch && (fit.kind != editionMatch || f.shared > fit.shared) {
			fit, confirmed = f, true
		}
	}
	if !confirmed && fit.kind == editionBlankForEdit && s.AutoApproveThreadCuts && threadConfirms(d, e, fileCut) {
		fit = editionFit{kind: editionMatch, shared: len(fileCut)}
	}
	cutForPlain := false
	if fit.kind == editionNoMatch && len(fileCut) == 0 && s.OfferCutForPlain && !label.Generic() {
		// plain file, BEQ for a named cut: offered for review, ranked below any BEQ that fits a plain file;
		// not when the library has that edition as another file (then this file isn't it)
		if own := ownedEditionFor(label, d); own != "" {
			return ownedReason(e.Edition, own), false, nil, nil
		}
		fit, cutForPlain = editionFit{kind: editionBlankForEdit}, true
	}
	if fit.kind == editionNoMatch {
		return fmt.Sprintf("a different edition (%s)", strings.TrimSpace(e.Edition)), false, nil, nil
	}

	approved := decided && dec.Approved
	// holds, most specific first
	switch {
	case approved:
	case special && d.TitleBlockedKinds[HoldSpecial]:
		return "you said no to BEQs not made for specials, for this special", false, nil, nil
	case fit.kind == editionBlankForEdit && !cutForPlain && d.TitleBlockedKinds[HoldBlankEdition]:
		return "you said no to BEQs without an edition, for this edition", false, nil, nil
	case cutForPlain && d.TitleBlockedKinds[HoldCutForPlain]:
		return "you said your file isn't that edition", false, nil, nil
	case special:
		hold = &Hold{Kind: HoldSpecial,
			Text: fmt.Sprintf("Season 0 special, and this BEQ is for %s, not made for specials: use it for this special?", specialFor)}
	case cutForPlain:
		hold = &Hold{
			Kind: HoldCutForPlain, RelabelTo: "",
			Text: fmt.Sprintf("Your file doesn't name an edition; the only BEQ for its track is for the %s. Is your file that edition?", quotedEdition(e.Edition)),
		}
	case fit.kind == editionBlankForEdit:
		hold = &Hold{
			Kind: HoldBlankEdition, RelabelTo: joinCut(fileCut),
			Text: fmt.Sprintf("This BEQ doesn't name an edition, and your file is the %s: use it for this edition?", editionPhrase(file.Edition)),
		}
	case warn != "":
		cat := categorize(warn)
		switch {
		case cat == WarnResolution && s.ApproveResolutionNotes:
		case cat == WarnCodec && s.ApproveCodecNotes:
		case cat == WarnEpisode:
		default:
			hold = &Hold{Kind: HoldWarning, Category: cat, Text: "Author warning: " + warn}
		}
	}
	if hold == nil && !approved && s.HoldAI && IsAICreated(e) {
		hold = &Hold{Kind: HoldAI, Text: "Made by the author's AI tool"}
	}
	if fit.kind == editionBlankForEdit && hold == nil {
		fit.kind = editionMatch // approved or thread-confirmed: counts as a match for this cut
	}

	rank = make([]int, rkLen+2)
	if s.HoldAI && IsAICreated(e) {
		// with AI-made BEQs held, a hand-made BEQ beats an AI-made one before anything else (even episode-specific);
		// an AI-made BEQ only comes up when nothing hand-made fits the track
		rank[rkHand] = -1
	}
	rank[rkEpisode] = episodeRank
	rank[rkEditionKind] = fit.kind
	rank[rkEditionShared] = fit.shared
	rank[rkEditionExtra] = -fit.extra
	// the resolution label only counts against a BEQ ("Blu-ray" on a 4K file); "UHD" on a 4K file is the same as
	// blank, so author order decides (the exact-codec check already keeps out BEQs made from a different track)
	if resLabel != "" && file.Resolution != "" && resLabel != file.Resolution {
		rank[rkRes] = -1
	}
	if resLabel != "" && resLabel == file.Resolution {
		rank[rkResMatch] = 1 // not a ranking rung (after every rung); marks a BEQ labelled for this file's resolution
		if resLabel == "1080p" {
			rank[rkResBD] = 1
		}
	}
	if resLabel != "" && resLabel == file.Resolution && containsFold(s.UHDTrusted, e.Author) {
		// a BEQ marked for the file's disc (UHD for 4K, Blu-ray for 1080p) from an author above the trust line
		// beats BEQs not marked for it
		rank[rkTrustRes] = 1
	}
	rank[rkAuthor] = -authorRank(e.Author, order)
	rank[rkSpecific] = -len(e.AudioTypes)
	soft := 0
	for w := range label.Soft {
		if w != "uhd" && w != "1080p" && fileSoft[w] {
			soft++
		}
	}
	rank[rkSoft] = soft
	if hasVersionNote(e) {
		rank[rkVersion] = 1
	}
	return "", true, hold, rank
}

var editionWord = regexp.MustCompile(`(?i)\b(edition|cut|version|release)s?$`)

// editionPhrase: "Extended" -> "Extended edition", "Extended Edition" / "Director's Cut" unchanged
func editionPhrase(name string) string {
	name = strings.TrimSpace(name)
	if editionWord.MatchString(name) {
		return name
	}
	return name + " edition"
}

// quotedEdition: `"Unrated" edition`, `"Extended Cut"`
func quotedEdition(name string) string {
	name = strings.TrimSpace(name)
	if editionWord.MatchString(name) {
		return fmt.Sprintf("%q", name)
	}
	return fmt.Sprintf("%q edition", name)
}

// ownedReason: why a BEQ isn't offered to a file with no edition: the library has that edition as another file
func ownedReason(beqEdition, owned string) string {
	norm := func(s string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), "")
	}
	if norm(beqEdition) == norm(owned) {
		return fmt.Sprintf("made for the %s, which you have as a separate file", quotedEdition(beqEdition))
	}
	return fmt.Sprintf("made for the %s, which you have as a separate file (%q)", quotedEdition(beqEdition), strings.TrimSpace(owned))
}

// ownedEditionFor: the user's other file of this film whose edition the BEQ label is for, or ""
func ownedEditionFor(label Label, d *Decisions) string {
	if d == nil {
		return ""
	}
	for _, own := range d.OwnedEditions {
		cut := FileCut(own)
		if len(cut) > 0 && fitEdition(label, cut).kind == editionMatch {
			return strings.TrimSpace(own)
		}
	}
	return ""
}

// alsoCuts: the enabled "also good for this cut" fixes for an entry
func alsoCuts(d *Decisions, id string) []string {
	if d == nil {
		return nil
	}
	out := []string{}
	for _, f := range d.Fixes {
		if f.Enabled && f.Kind == FixAlsoCut && f.EntryID == id {
			v := strings.TrimSpace(f.Value)
			if v == "" {
				v = "Theatrical"
			}
			out = append(out, v)
		}
	}
	return out
}

// threadConfirms: the BEQ thread says this blank BEQ is good for the file's cut
func threadConfirms(d *Decisions, e *Entry, fileCut map[string]bool) bool {
	if d == nil {
		return false
	}
	for _, c := range d.ThreadCuts[e.ID] {
		if fitEdition(ParseLabel(c), fileCut).kind == editionMatch {
			return true
		}
	}
	return false
}

// seasonField reads the catalogue's season field: "1", "02", "02E01", "1E1, 3-5", "01E03-E05", "S01E02",
// "2 -- Episodes 1-3"
var seasonField = regexp.MustCompile(`(?i)^\s*s?(\d+)\s*(?:(?:e|--\s*episodes?)\s*(.+?))?\s*$`)

// episodeFit: 1 when the BEQ lists episodes and this is one of them (episode-specific beats season-wide), or why not
func episodeFit(e *Entry, seasonEps map[int]bool, episode int) (int, string) {
	eps := parseEpisodes(e.Episodes)
	for n := range seasonEps {
		eps[n] = true
	}
	if len(eps) == 0 {
		return 0, ""
	}
	if episode > 0 && !eps[episode] {
		return 0, "made for other episodes"
	}
	return 1, ""
}

func parseSeason(s string) (season int, eps map[int]bool, ok bool) {
	m := seasonField.FindStringSubmatch(s)
	if m == nil {
		return 0, nil, false
	}
	season, _ = strconv.Atoi(m[1])
	return season, parseEpisodes(m[2]), true
}

func parseEpisodes(s string) map[int]bool {
	out := map[int]bool{}
	s = strings.NewReplacer("E", "", "e", "").Replace(s)
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if a, b, found := strings.Cut(p, "-"); found {
			x, err1 := strconv.Atoi(strings.TrimSpace(a))
			y, err2 := strconv.Atoi(strings.TrimSpace(b))
			// a nonsense range ("1-999999999", "9-2") is ignored rather than listed
			if err1 == nil && err2 == nil && x >= 0 && y >= x && y-x <= maxEpisodeRange {
				for i := x; i <= y; i++ {
					out[i] = true
				}
			}
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			out[n] = true
		}
	}
	return out
}

// maxEpisodeRange: the longest episode range taken from the catalogue (long-running shows have a few hundred)
const maxEpisodeRange = 1000

func orUnknown(s string) string {
	if strings.TrimSpace(s) == "" {
		return "unknown"
	}
	return s
}

func greater(a, b []int) bool {
	for i := 0; i < rkLen && i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func equal(a, b []int) bool {
	for i := 0; i < rkLen && i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func firstDiff(a, b []int) int {
	for i := 0; i < rkLen && i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return rkLen - 1
}

func noMatchWhy(codec string, cands []Candidate) string {
	if len(cands) == 0 {
		return "No BEQ for this title"
	}
	var fit []Candidate
	for _, c := range cands {
		if hasCodec(c.Entry.AudioTypes, codec) {
			fit = append(fit, c)
		}
	}
	if len(fit) > 0 {
		episodes, editions := true, []string{}
		for _, c := range fit {
			episodes = episodes && episodeReason.MatchString(c.Reason)
			if m := editionReason.FindStringSubmatch(c.Reason); m != nil {
				editions = append(editions, m[1])
			}
		}
		switch {
		case episodes:
			return "No BEQ for this episode"
		case len(editions) == len(fit):
			return "No BEQ for this edition (only for: " + strings.Join(uniq(editions), ", ") + ")"
		}
		return "BEQs exist for your track, but none fit: " + fit[0].Reason
	}
	return fmt.Sprintf("No BEQ for this track (%s)", orUnknown(codec))
}

var (
	episodeReason = regexp.MustCompile(`^made for (other episodes|episodes of season \d+|season \d+)`)
	editionReason = regexp.MustCompile(`^a different edition \((.*)\)$`)
)

func uniq(l []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, x := range l {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func winWhy(best *Candidate, ok []*Candidate) string {
	// the runner-up: the first BEQ that isn't the same filters under another label (those rank equal)
	var next *Candidate
	for _, c := range ok[1:] {
		if !equal(c.Rank, best.Rank) {
			next = c
			break
		}
	}
	if len(ok) == 1 {
		return "Only BEQ for this track"
	}
	if next == nil {
		return "Only BEQ for this track (listed under several labels)"
	}
	switch r := firstDiff(best.Rank, next.Rank); r {
	case rkAuthor:
		return "Author preference"
	case rkHand:
		return "Hand-made BEQ (the others are AI-made)"
	case rkEpisode:
		return "Episode-specific BEQ"
	case rkTrustRes:
		if isBluRay(best) {
			return "Blu-ray BEQ from a trusted author"
		}
		return "UHD BEQ from a trusted author"
	default:
		return "Won on " + rungNames[r]
	}
}

// codec spellings found in the catalogue that mean the same audio type
var codecSpelling = strings.NewReplacer(
	"DTS HD-MA", "DTS-HD MA", "DTS.HD MA", "DTS-HD MA", "DTS-HD HA", "DTS-HD MA",
	"DD+ 5 1", "DD+ 5.1", "DD+ 5.1 Atmos", "DD+ Atmos", "AC3 5.1", "DD 5.1", "AC3 2.0", "DD 2.0",
)

func normCodec(s string) string {
	return strings.ToLower(codecSpelling.Replace(strings.Join(strings.Fields(s), " ")))
}

// hasCodec reports whether an entry's audio types include the codec, allowing for catalogue spelling variants
func hasCodec(types []string, codec string) bool {
	n := normCodec(codec)
	for _, t := range types {
		if normCodec(t) == n {
			return true
		}
	}
	return false
}
