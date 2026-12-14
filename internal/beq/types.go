// Package beq chooses which BEQ catalogue entry to load for a file. It holds the selection rules only: no I/O.
// The caller supplies the catalogue entries for the title, the file's details, the settings and the user's
// decisions (approvals, blocks, fixes and overrides), and gets back what to load, or why nothing loads.
package beq

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Entry is a BEQ catalogue entry, as ezBEQ's search API returns it
type Entry struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	AltTitle    string    `json:"altTitle,omitempty"`
	Year        FlexInt   `json:"year"`
	AudioTypes  []string  `json:"audioTypes"`
	Author      string    `json:"author"`
	Edition     string    `json:"edition"`
	Note        string    `json:"note"`
	Warnings    FlexList  `json:"warning"`
	Language    string    `json:"language"`
	Source      string    `json:"source"`
	Digest      string    `json:"digest"`
	MV          FlexFloat `json:"mv"`
	TMDB        string    `json:"theMovieDB"`
	AVS         string    `json:"avs"` // the AVS forum post the BEQ was published in
	ContentType string    `json:"content_type"`
	Season      string    `json:"season"`
	Episodes    string    `json:"episode"`
	CreatedAt   FlexInt   `json:"created_at"`
	UpdatedAt   FlexInt   `json:"updated_at"`
	// Filters is only used to spot placeholder entries without any filter; nil means unknown
	Filters []json.RawMessage `json:"filters,omitempty"`
}

// Label is a short description: author · edition · codecs. The edition is shown only when it names one
// (Extended, Director's Cut, ...): not for a BEQ with no edition, a format-only label ("UHD") or "Both cuts",
// and not for Theatrical, the base version (LabelAmong shows Theatrical when it was picked over another edition).
func (e *Entry) Label() string { return e.label(e.NamesEdition()) }

// LabelAmong is Label for a BEQ chosen from others: Theatrical is shown when another BEQ for the title
// names a different edition, so the label says which edition won.
func (e *Entry) LabelAmong(others []Entry) string {
	show := e.NamesEdition()
	if !show && ParseLabel(e.Edition).Theatrical() {
		for i := range others {
			if others[i].ID != e.ID && others[i].NamesEdition() {
				show = true
				break
			}
		}
	}
	return e.label(show)
}

// NamesEdition reports whether the BEQ's edition names an edition other than Theatrical
func (e *Entry) NamesEdition() bool { return len(FileCut(e.Edition)) > 0 }

func (e *Entry) label(showEdition bool) string {
	s := e.Author
	if showEdition {
		s += " · " + strings.TrimSpace(e.Edition)
	}
	s += " · " + strings.Join(e.AudioTypes, "/")
	if l := e.lang(); l != "English" {
		s += " · " + l
	}
	return s
}

// MarshalJSON adds the display label, so the web page shows the same label as the logs
func (e Entry) MarshalJSON() ([]byte, error) {
	type plain Entry
	return json.Marshal(struct {
		plain
		DisplayLabel string `json:"label"`
	}{plain(e), e.Label()})
}

func (e *Entry) lang() string {
	l := strings.TrimSpace(e.Language)
	if l == "" || strings.EqualFold(l, "unknown") {
		return "English"
	}
	return l
}

// File is what is known about the playing (or scanned) file
type File struct {
	// Codec is the catalogue audio type of the track, e.g. "DTS:X", "LPCM 5.1". Empty when unknown.
	Codec string
	// CodecAlternatives are tried in order after Codec finds nothing: aliases ("DD+" for a DD+ 5.1 track), or,
	// when Codec is empty, GoWatchIt's original guess-and-try codes
	CodecAlternatives []string
	// Resolution is "uhd", "1080p" or "" (unknown, or below 1080p)
	Resolution string
	// Edition is the file's edition as Plex (or the file name) has it, e.g. "Extended Edition"; empty for plain
	Edition string
	// Languages the track may be in, as catalogue names ("English", "Japanese"). Empty: unknown.
	// More than one when the code is ambiguous (Plex "zho" is Mandarin or Cantonese).
	Languages []string
	// FileName, used for tie-break words
	FileName string
	// Episode, for TV BEQs: season and episode number (0 = unknown)
	Season, Episode int
	// Special: a season 0 episode (Plex says season 0, or the file name says S00Exx). Only a BEQ made for season 0
	// loads on its own; a BEQ for the whole series or all of another season waits in the review queue.
	Special bool
}

// Settings that shape the selection
type Settings struct {
	// AuthorOrder: earlier is preferred; authors not listed come after all listed ones
	AuthorOrder []string
	// Blacklist: never loaded
	Blacklist []string
	// HoldAI holds BEQs marked "AI Created" for review
	HoldAI bool
	// AutoApproveThreadCuts lets a blank BEQ load for an edition file when the BEQ thread says it fits that cut
	AutoApproveThreadCuts bool
	// ApproveResolutionNotes / ApproveCodecNotes: category switches for warnings the rules already enforce
	ApproveResolutionNotes bool
	ApproveCodecNotes      bool
	// UnknownLanguage: the language assumed for a track with none (blank = English)
	UnknownLanguage string
	// OfferCutForPlain: a plain file whose only BEQs name a cut ("Final Cut", "Extended") gets that BEQ in the
	// review queue instead of no match (GoWatchIt's old "loose edition matching" loaded it without asking)
	OfferCutForPlain bool
	// UHDTrusted: authors whose BEQ marked for the file's disc (UHD for 4K, Blu-ray for 1080p; edition or note) beats
	// BEQs not marked for it
	UHDTrusted []string
}

// FixKind of a manual fix on a catalogue entry
type FixKind string

const (
	FixRelabel    FixKind = "relabel"     // treat the entry's edition as Value
	FixExclude    FixKind = "exclude"     // never load the entry
	FixExtraCodec FixKind = "extra_codec" // the entry is also valid for codec Value
	FixAlsoCut    FixKind = "also_cut"    // the entry is also good for cut Value ("" or "Theatrical" = plain files); its own label stays
)

// Fix is a manual correction of one catalogue entry
type Fix struct {
	EntryID string
	Digest  string // the version it was made for: finds the entry again when ezBEQ renumbers its catalogue
	Kind    FixKind
	Value   string
	Enabled bool
}

// OverrideMode for one title
type OverrideMode string

const (
	OverrideAuto  OverrideMode = ""
	OverridePin   OverrideMode = "pin"
	OverrideNever OverrideMode = "never"
)

// Override is the user's choice for one title
type Override struct {
	Mode    OverrideMode
	EntryID string
	Digest  string // the version that was pinned; a changed digest asks again
	// EntryTitle: the pinned BEQ's catalogue title, so a BEQ found by hand ("Find a BEQ") is fetched even when
	// the title's own search doesn't return it
	EntryTitle string
}

// Decision on a held BEQ, keyed by entry ID and valid for one digest only (an updated BEQ asks again)
type Decision struct {
	Approved bool // false = blocked
	Digest   string
}

// Decisions are the user's choices that apply to this selection
type Decisions struct {
	ByEntry  map[string]Decision // approvals and blocks
	Fixes    []Fix
	Override *Override
	// ThreadCuts: entry ID -> cut labels the BEQ thread confirms a blank BEQ is good for
	ThreadCuts map[string][]string
	// TitleBlocks: entry ID -> digest blocked for this title only (a blank BEQ for this cut, a cut BEQ for this
	// plain file): the same BEQ still loads for the film's other files
	TitleBlocks map[string]string
	// TitleBlockedKinds: questions answered "no" for this title (a season 0 special, a blank BEQ for this edition):
	// every BEQ that would ask the same question for this file is turned down too, not just the one blocked
	TitleBlockedKinds map[HoldKind]bool
	// OwnedEditions: the editions of the user's other files of this film (same film, separate Plex items), so a
	// file with no edition isn't asked whether it is an edition the library already has as its own file
	OwnedEditions []string
}

// remap: ezBEQ renumbers its catalogue entries (their IDs) whenever the catalogue updates, while a BEQ's digest
// stays the same until its author changes it. So decisions, blocks, fixes and a Manual Override saved under an
// old ID are moved to the entry that has the same digest now; nothing else changes.
func (d *Decisions) remap(entries []Entry) *Decisions {
	if d == nil {
		return nil
	}
	// digest -> ID now; a digest shared by several of these entries (one filter file listed under several
	// tracks) is left out: which of them a saved choice meant isn't known
	cur := map[string]string{}
	shared := map[string]bool{}
	ids := map[string]bool{}
	for i := range entries {
		ids[entries[i].ID] = true
		if dg := entries[i].Digest; dg != "" {
			if _, seen := cur[dg]; seen {
				shared[dg] = true
			}
			cur[dg] = entries[i].ID
		}
	}
	for dg := range shared {
		delete(cur, dg)
	}
	out := *d
	if len(d.ByEntry) > 0 {
		out.ByEntry = make(map[string]Decision, len(d.ByEntry))
		for id, x := range d.ByEntry {
			out.ByEntry[id] = x
		}
		for id, x := range d.ByEntry {
			if now, ok := cur[x.Digest]; ok && now != id {
				if _, taken := d.ByEntry[now]; !taken {
					out.ByEntry[now] = x
				}
			}
		}
	}
	if len(d.TitleBlocks) > 0 {
		out.TitleBlocks = make(map[string]string, len(d.TitleBlocks))
		for id, dg := range d.TitleBlocks {
			out.TitleBlocks[id] = dg
			if now, ok := cur[dg]; ok {
				out.TitleBlocks[now] = dg
			}
		}
	}
	if len(d.Fixes) > 0 {
		out.Fixes = append([]Fix(nil), d.Fixes...)
		for _, f := range d.Fixes {
			if now, ok := cur[f.Digest]; ok && now != f.EntryID {
				g := f
				g.EntryID = now
				out.Fixes = append(out.Fixes, g)
			}
		}
	}
	if o := d.Override; o != nil && o.Mode == OverridePin && o.EntryID != "" && !ids[o.EntryID] {
		if now, ok := cur[o.Digest]; ok {
			p := *o
			p.EntryID = now
			out.Override = &p
		}
	}
	return &out
}

func (d *Decisions) decision(e *Entry) (Decision, bool) {
	if d == nil || d.ByEntry == nil {
		return Decision{}, false
	}
	x, ok := d.ByEntry[e.ID]
	if !ok || x.Digest != e.Digest {
		return Decision{}, false
	}
	return x, true
}

// Status of a selection
type Status string

const (
	StatusLoads      Status = "Loads"
	StatusHeld       Status = "Held"
	StatusNoMatch    Status = "No match"
	StatusOverridden Status = "Overridden"
	StatusNever      Status = "Never"
)

// HoldKind says why a BEQ waits for review
type HoldKind string

const (
	HoldWarning      HoldKind = "warning"
	HoldAI           HoldKind = "ai"
	HoldBlankEdition HoldKind = "blank_edition"
	HoldCutForPlain  HoldKind = "cut_for_plain" // plain file, but the only BEQ for the track names a cut
	HoldSpecial      HoldKind = "special"       // season 0 special, and the BEQ isn't made for season 0
	HoldTie          HoldKind = "tie"
	HoldUHDMix       HoldKind = "uhd_mix" // author order picked an unmarked BEQ; a UHD one's bass differs a lot
	HoldBDMix        HoldKind = "bd_mix"  // the same for a Blu-ray file and a BEQ marked Blu-ray
	HoldPinUpdated   HoldKind = "pin_updated"
)

// Hold is a reason a candidate can't load without approval
type Hold struct {
	Kind     HoldKind
	Category WarningCategory // for warnings
	Text     string
	// RelabelTo: for blank_edition, the edition an approval relabels the entry to
	RelabelTo string
}

// Candidate is one catalogue entry with the verdict on it
type Candidate struct {
	Entry  Entry
	OK     bool   // passed every filter (it may still be held)
	Reason string // why it was rejected, or why it lost / won
	Hold   *Hold
	Rank   []int `json:"-"`
}

// Result of a selection
type Result struct {
	Status     Status
	Chosen     *Entry // what loads (Loads, Overridden)
	Codec      string // the codec the match was made for
	Why        string
	Held       *Candidate // the best candidate, when it waits for review
	Ties       []Entry    // for a tie hold: the tied entries
	Candidates []Candidate
}

// FlexInt accepts a JSON number or a string
type FlexInt int64

func (f *FlexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		*f = FlexInt(i)
		return nil
	}
	if x, err := strconv.ParseFloat(s, 64); err == nil {
		*f = FlexInt(int64(x))
		return nil
	}
	*f = 0
	return nil
}

// FlexFloat accepts a JSON number or a string
type FlexFloat float64

func (f *FlexFloat) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	x, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		*f = 0
		return nil
	}
	*f = FlexFloat(x)
	return nil
}

// FlexList accepts a JSON list of strings or one string
type FlexList []string

func (f *FlexList) UnmarshalJSON(b []byte) error {
	var l []string
	if err := json.Unmarshal(b, &l); err == nil {
		*f = l
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		if strings.TrimSpace(s) == "" {
			*f = nil
		} else {
			*f = []string{s}
		}
		return nil
	}
	*f = nil
	return nil
}
