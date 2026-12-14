package beq

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

var owenOrder = []string{"aron7awol", "t1g8rsfan", "mobe1969", "mikejl", "kaelaria", "halcyon888", "bombaycat007"}

func defaultSettings() Settings {
	return Settings{AuthorOrder: owenOrder, HoldAI: true, AutoApproveThreadCuts: true}
}

func loadSubset(t *testing.T) []Entry {
	t.Helper()
	b, err := os.ReadFile("testdata/catalogue_subset.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []Entry
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	return all
}

func titleEntries(all []Entry, title string, year int64) []Entry {
	out := []Entry{}
	for _, e := range all {
		if e.Title == title && int64(e.Year) == year {
			out = append(out, e)
		}
	}
	return out
}

func english() []string { return []string{"English"} }

// The 12 movies from the "Current matches" mockup, against the real catalogue entries
func TestOwenLibraryExamples(t *testing.T) {
	all := loadSubset(t)
	cases := []struct {
		title   string
		year    int64
		file    File
		status  Status
		author  string
		edition string
		codec   string // expected to be in the chosen entry's audio types
		hold    HoldKind
	}{
		{"The Italian Job", 2003, File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}, StatusLoads, "aron7awol", "", "DTS-HD MA 5.1", ""},
		{"Jurassic Park", 1993, File{Codec: "DTS:X", Resolution: "uhd", Languages: english()}, StatusLoads, "aron7awol", "", "DTS:X", ""},
		{"Con Air", 1997, File{Codec: "LPCM 5.1", Resolution: "1080p", Languages: english()}, StatusLoads, "mobe1969", "", "LPCM 5.1", ""},
		{"Godzilla Minus One", 2023, File{Codec: "Atmos", Resolution: "uhd", Languages: []string{"Japanese"}}, StatusLoads, "t1g8rsfan", "", "Atmos", ""},
		{"Black Panther: Wakanda Forever", 2022, File{Codec: "Atmos", Resolution: "uhd", Languages: english()}, StatusLoads, "aron7awol", "", "Atmos", ""},
		{"The Nightmare Before Christmas", 1993, File{Codec: "DTS-HD MA 7.1", Resolution: "uhd", Languages: english()}, StatusLoads, "aron7awol", "", "DTS-HD MA 7.1", ""},
		{"X-Men: The Last Stand", 2006, File{Codec: "DTS-HD MA 6.1", Resolution: "uhd", Languages: english()}, StatusLoads, "aron7awol", "", "DTS-HD MA 6.1", ""},
		{"Iron Man", 2008, File{Codec: "Atmos", Resolution: "uhd", Languages: english()}, StatusLoads, "aron7awol", "", "Atmos", ""},
		{"A Complete Unknown", 2024, File{Codec: "Atmos", Resolution: "uhd", Languages: english()}, StatusLoads, "remixmark", "", "Atmos", ""},
		{"Home Alone", 1990, File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}, StatusHeld, "mobe1969", "", "DTS-HD MA 5.1", HoldWarning},
		{"Charlie Wilson's War", 2007, File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}, StatusHeld, "remixmark", "UHD", "DTS-HD MA 5.1", HoldAI},
		{"Casino Royale", 2006, File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Edition: "Extended Edition", Languages: english()}, StatusHeld, "aron7awol", "", "DTS-HD MA 5.1", HoldBlankEdition},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			es := titleEntries(all, tc.title, tc.year)
			if len(es) == 0 {
				t.Fatal("no fixture entries")
			}
			r := Select(tc.file, es, defaultSettings(), nil)
			if r.Status != tc.status {
				t.Fatalf("status %q, want %q (%s)", r.Status, tc.status, r.Why)
			}
			var got *Entry
			if r.Status == StatusHeld {
				got = &r.Held.Entry
				if r.Held.Hold == nil || r.Held.Hold.Kind != tc.hold {
					t.Fatalf("hold %+v, want %s", r.Held.Hold, tc.hold)
				}
			} else {
				got = r.Chosen
			}
			if got.Author != tc.author || strings.TrimSpace(got.Edition) != tc.edition || !containsFold(got.AudioTypes, tc.codec) {
				t.Fatalf("got %s, want %s · %q · %s (%s)", got.Label(), tc.author, tc.edition, tc.codec, r.Why)
			}
		})
	}
}

func TestHomeAloneApprovedByCategorySwitch(t *testing.T) {
	es := titleEntries(loadSubset(t), "Home Alone", 1990)
	s := defaultSettings()
	s.ApproveResolutionNotes = true
	r := Select(File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}, es, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "mobe1969" {
		t.Fatalf("got %s %+v", r.Status, r.Chosen)
	}
	// a 1080p file can't use the UHD-only BEQ at all; remixmark's UHD one ranks below as a mismatched label
	r = Select(File{Codec: "DTS-HD MA 5.1", Resolution: "1080p", Languages: english()}, es, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "remixmark" {
		t.Fatalf("1080p: got %s %v", r.Status, r.Chosen)
	}
}

func TestApprovalAndUpdatedDigest(t *testing.T) {
	es := titleEntries(loadSubset(t), "Charlie Wilson's War", 2007)
	e := es[0]
	f := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}
	d := &Decisions{ByEntry: map[string]Decision{e.ID: {Approved: true, Digest: e.Digest}}}
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusLoads {
		t.Fatalf("approved: %s", r.Status)
	}
	// author updated the BEQ: approval no longer counts
	d.ByEntry[e.ID] = Decision{Approved: true, Digest: "old"}
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusHeld {
		t.Fatalf("updated: %s", r.Status)
	}
	// blocked
	d.ByEntry[e.ID] = Decision{Approved: false, Digest: e.Digest}
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusNoMatch {
		t.Fatalf("blocked: %s", r.Status)
	}
	// AI hold switched off
	s := defaultSettings()
	s.HoldAI = false
	if r := Select(f, es, s, nil); r.Status != StatusLoads {
		t.Fatalf("hold AI off: %s", r.Status)
	}
}

func TestCasinoRoyaleAlsoCutFix(t *testing.T) {
	es := titleEntries(loadSubset(t), "Casino Royale", 2006)
	f := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Edition: "Extended Edition", Languages: english()}
	r := Select(f, es, defaultSettings(), nil)
	if r.Held == nil || r.Held.Hold.RelabelTo != "extended" {
		t.Fatalf("relabel target: %+v", r.Held)
	}
	// approving it adds "also good for this cut"
	d := &Decisions{Fixes: []Fix{{EntryID: r.Held.Entry.ID, Kind: FixAlsoCut, Value: r.Held.Hold.RelabelTo, Enabled: true}}}
	r = Select(f, es, defaultSettings(), d)
	if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("after approval: %s %v", r.Status, r.Chosen)
	}
	// the plain file of the same film keeps the blank BEQ (a relabel would have taken it away)
	plain := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}
	for _, dd := range []*Decisions{nil, d} {
		r = Select(plain, es, defaultSettings(), dd)
		if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
			t.Fatalf("plain: %s", r.Status)
		}
	}
	// switched off: held again
	d.Fixes[0].Enabled = false
	if r = Select(f, es, defaultSettings(), d); r.Status != StatusHeld {
		t.Fatalf("fix off: %s", r.Status)
	}
}

func TestCutForPlainOffered(t *testing.T) {
	e := Entry{ID: "fc", Title: "Apocalypse Now", Year: 1979, Author: "aron7awol", Edition: "Final Cut", AudioTypes: FlexList{"Atmos"}, Language: "English", Digest: "x"}
	blank := Entry{ID: "b", Title: "Apocalypse Now", Year: 1979, Author: "mobe1969", AudioTypes: FlexList{"Atmos"}, Language: "English", Digest: "y"}
	plain := File{Codec: "Atmos", Resolution: "uhd", Languages: english()}
	s := defaultSettings()
	s.OfferCutForPlain = true
	r := Select(plain, []Entry{e}, s, nil)
	if r.Status != StatusHeld || r.Held.Hold.Kind != HoldCutForPlain {
		t.Fatalf("offered: %s %+v", r.Status, r.Held)
	}
	// approving adds "also good for plain files"
	d := &Decisions{Fixes: []Fix{{EntryID: "fc", Kind: FixAlsoCut, Value: r.Held.Hold.RelabelTo, Enabled: true}}}
	if r = Select(plain, []Entry{e}, s, d); r.Status != StatusLoads {
		t.Fatalf("approved: %s", r.Status)
	}
	// a BEQ that fits a plain file always beats the offer, whatever the author order
	if r = Select(plain, []Entry{e, blank}, s, nil); r.Status != StatusLoads || r.Chosen.ID != "b" {
		t.Fatalf("blank should win: %s %v", r.Status, r.Chosen)
	}
	// a file with a different cut is still not offered
	other := plain
	other.Edition = "Redux"
	if r = Select(other, []Entry{e}, s, nil); r.Status != StatusNoMatch {
		t.Fatalf("redux file: %s", r.Status)
	}
}

func TestAlsoCutForPlainFile(t *testing.T) {
	e := Entry{ID: "fc", Title: "Apocalypse Now", Year: 1979, Author: "aron7awol", Edition: "Final Cut", AudioTypes: FlexList{"Atmos"}, Language: "English", Digest: "x"}
	plain := File{Codec: "Atmos", Resolution: "uhd", Languages: english()}
	if r := Select(plain, []Entry{e}, defaultSettings(), nil); r.Status != StatusNoMatch {
		t.Fatalf("no fix: %s", r.Status)
	}
	d := &Decisions{Fixes: []Fix{{EntryID: "fc", Kind: FixAlsoCut, Value: "", Enabled: true}}}
	if r := Select(plain, []Entry{e}, defaultSettings(), d); r.Status != StatusLoads {
		t.Fatalf("with fix: %s %s", r.Status, r.Why)
	}
	// the Final Cut file still loads it without the fix
	fc := plain
	fc.Edition = "Final Cut"
	if r := Select(fc, []Entry{e}, defaultSettings(), nil); r.Status != StatusLoads {
		t.Fatalf("final cut file: %s", r.Status)
	}
}

func TestPinnedCodec(t *testing.T) {
	e := Entry{ID: "p", Author: "x", AudioTypes: FlexList{"DTS-HD MA 5.1", "Atmos"}, Digest: "d"}
	d := &Decisions{Override: &Override{Mode: OverridePin, EntryID: "p", Digest: "d"}}
	if r := Select(File{CodecAlternatives: []string{"TrueHD 7.1", "Atmos"}}, []Entry{e}, defaultSettings(), d); r.Codec != "Atmos" || r.Status != StatusOverridden {
		t.Fatalf("original logic: %q %s", r.Codec, r.Status)
	}
	if r := Select(File{}, []Entry{e}, defaultSettings(), d); r.Codec != "DTS-HD MA 5.1" {
		t.Fatalf("unknown track: %q", r.Codec)
	}
}

func TestThreadConfirmedCut(t *testing.T) {
	es := titleEntries(loadSubset(t), "Casino Royale", 2006)
	aron := es[0]
	for _, e := range es {
		if e.Author == "aron7awol" {
			aron = e
		}
	}
	f := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Edition: "Extended Edition", Languages: english()}
	d := &Decisions{ThreadCuts: map[string][]string{aron.ID: {"Extended"}}}
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusLoads || r.Chosen.ID != aron.ID {
		t.Fatalf("thread confirmed: %s", r.Status)
	}
	s := defaultSettings()
	s.AutoApproveThreadCuts = false
	if r := Select(f, es, s, d); r.Status != StatusHeld {
		t.Fatalf("toggle off: %s", r.Status)
	}
}

func TestVersionNoteAndTieHold(t *testing.T) {
	all := loadSubset(t)
	// Charlie's Angels: mobe1969 Atmos twice, one noted "version 2"
	es := titleEntries(all, "Charlie's Angels", 2000)
	r := Select(File{Codec: "Atmos", Resolution: "uhd", Languages: english()}, es, defaultSettings(), nil)
	if r.Status == StatusLoads && !hasVersionNote(r.Chosen) {
		t.Fatalf("picked %s, want the version 2 one", r.Chosen.Label())
	}
	// The 13th Warrior: mobe French vs German Blu-ray: a tie, held for you to pick
	es = titleEntries(all, "The 13th Warrior", 1999)
	r = Select(File{Codec: "DTS-HD MA 5.1", Resolution: "1080p", Languages: english()}, es, defaultSettings(), nil)
	t.Logf("13th Warrior: %s %s", r.Status, r.Why)
	if r.Status == StatusHeld {
		if r.Held.Hold.Kind != HoldTie || len(r.Ties) < 2 {
			t.Fatalf("want tie hold, got %+v", r.Held.Hold)
		}
		// picking one resolves it
		d := &Decisions{ByEntry: map[string]Decision{r.Ties[1].ID: {Approved: true, Digest: r.Ties[1].Digest}}}
		r2 := Select(File{Codec: "DTS-HD MA 5.1", Resolution: "1080p", Languages: english()}, es, defaultSettings(), d)
		if r2.Status != StatusLoads || r2.Chosen.ID != r.Ties[1].ID {
			t.Fatalf("after pick: %s", r2.Status)
		}
	}
}

func TestOverrides(t *testing.T) {
	es := titleEntries(loadSubset(t), "Jurassic Park", 1993)
	f := File{Codec: "DTS:X", Resolution: "uhd", Languages: english()}
	var mobe Entry
	for _, e := range es {
		if e.Author == "mobe1969" && containsFold(e.AudioTypes, "DTS:X") {
			mobe = e
		}
	}
	d := &Decisions{Override: &Override{Mode: OverridePin, EntryID: mobe.ID, Digest: mobe.Digest}}
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusOverridden || r.Chosen.ID != mobe.ID {
		t.Fatalf("pin: %s", r.Status)
	}
	d.Override.Digest = "older"
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusHeld || r.Held.Hold.Kind != HoldPinUpdated {
		t.Fatalf("pin updated: %s", r.Status)
	}
	d.Override = &Override{Mode: OverrideNever}
	if r := Select(f, es, defaultSettings(), d); r.Status != StatusNever {
		t.Fatalf("never: %s", r.Status)
	}
}

func TestExtraCodecAndExcludeFixes(t *testing.T) {
	es := titleEntries(loadSubset(t), "The Nightmare Before Christmas", 1993)
	var mobe Entry
	for _, e := range es {
		if e.Author == "mobe1969" {
			mobe = e
		}
	}
	f := File{Codec: "DTS-HD MA 7.1", Resolution: "uhd", Languages: english()}
	d := &Decisions{Fixes: []Fix{{EntryID: mobe.ID, Kind: FixExtraCodec, Value: "DTS-HD MA 7.1", Enabled: true}}}
	r := Select(f, es, defaultSettings(), d)
	if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("extra codec should not beat author order: %v", r.Chosen)
	}
	for _, e := range es {
		if e.Author == "aron7awol" {
			d.Fixes = append(d.Fixes, Fix{EntryID: e.ID, Kind: FixExclude, Enabled: true})
		}
	}
	r = Select(f, es, defaultSettings(), d)
	if r.Status != StatusLoads || r.Chosen.Author != "mobe1969" {
		t.Fatalf("after exclude: %s %v", r.Status, r.Chosen)
	}
	// a disabled fix does nothing
	d.Fixes[1].Enabled = false
	if r = Select(f, es, defaultSettings(), d); r.Chosen.Author != "aron7awol" {
		t.Fatal("disabled fix applied")
	}
}

func TestOption2SameAuthorMostSpecific(t *testing.T) {
	es := []Entry{
		{ID: "1", Author: "aron7awol", AudioTypes: []string{"DD+ Atmos", "Atmos"}, Digest: "a"},
		{ID: "2", Author: "aron7awol", AudioTypes: []string{"Atmos"}, Digest: "b"},
		{ID: "3", Author: "mobe1969", AudioTypes: []string{"Atmos"}, Digest: "c"},
	}
	r := Select(File{Codec: "Atmos", Languages: english()}, es, defaultSettings(), nil)
	if r.Chosen.ID != "2" {
		t.Fatalf("got %s", r.Chosen.ID)
	}
	// only the multi-codec one from aron: author order still wins over mobe's dedicated one
	r = Select(File{Codec: "Atmos", Languages: english()}, []Entry{es[0], es[2]}, defaultSettings(), nil)
	if r.Chosen.ID != "1" {
		t.Fatalf("got %s", r.Chosen.ID)
	}
}

func TestEditionMatching(t *testing.T) {
	cases := []struct {
		beq, file string
		kind      int
	}{
		{"", "", editionMatch},
		{"Theatrical Cut", "", editionMatch},
		{"Extended Cut", "", editionNoMatch},
		{"", "Extended Edition", editionBlankForEdit},
		{"UHD", "Extended Edition", editionBlankForEdit},
		{"Extended Cut", "Extended Edition", editionMatch},
		{"Director's Cut", "Extended Edition", editionNoMatch},
		{"DC+SE+TC", "Director's Cut", editionMatch},
		{"DC+SE+TC", "", editionMatch},
		{"Both cuts", "Unrated", editionWildcard},
		{"Russian Blu-Ray", "", editionNoMatch},
		{"U.S. Cut", "", editionNoMatch},
		{"Criterion Collection Blu-ray", "", editionMatch},
		{"Disc 1", "", editionNoMatch},
		{">35Hz", "", editionNoMatch},
		{"Uncut", "Unrated", editionMatch},
		{"English", "", editionMatch},
		{"Japanese Cut", "", editionNoMatch},
		{"Project 4K77", "Project 4K77", editionMatch},
		{"Theratrical Cut", "", editionMatch},
	}
	for _, c := range cases {
		got := fitEdition(ParseLabel(c.beq), FileCut(c.file)).kind
		if got != c.kind {
			t.Errorf("BEQ %q, file %q: %d, want %d (parts %v)", c.beq, c.file, got, c.kind, ParseLabel(c.beq).Parts)
		}
	}
}

func TestWarningCategories(t *testing.T) {
	cases := map[string]WarningCategory{
		"UHD ONLY - DO NOT USE ON BLU-RAY": WarnResolution,
		"BLU-RAY ONLY":                     WarnResolution,
		"UHD ONLY":                         WarnResolution,
		"DO NOT USE WITH BLU-RAY. Lossy Streamed Atmos only":                                                                     WarnOther,
		"German UHD / BR only. DO NOT USE ON Well-Go Blu-Ray":                                                                    WarnOther,
		"This is ONLY for the Atmos track!!! If you use this BEQ with the DTS-HD track, you are risking breaking your system!!!": WarnCodec,
		"Episodes 1-11 Only":                                       WarnEpisode,
		"All Episodes Except Episode 2!":                           WarnEpisode,
		"Episode 11 is HOT natively. Do NOT apply this BEQ to it!": WarnEpisode,
		"DO NOT USE UNTIL AFTER 40 SECONDS":                        WarnOther,
		"Russian Blu-Ray ONLY!":                                    WarnOther,
		"\n    ":                                                   WarnNone,
	}
	for w, want := range cases {
		if got := categorize(w); got != want {
			t.Errorf("%q: %q, want %q", w, got, want)
		}
	}
	if episodeAllowed("Episode 11 is HOT natively. Do NOT apply this BEQ to it!", 11) {
		t.Error("episode 11 allowed")
	}
	if !episodeAllowed("Episodes 1-11 Only", 4) || episodeAllowed("Episodes 1-11 Only", 12) {
		t.Error("range")
	}
}

func TestLanguageUnknownPrefersEnglish(t *testing.T) {
	es := []Entry{
		{ID: "1", Author: "aron7awol", AudioTypes: []string{"Atmos"}, Language: "Japanese"},
		{ID: "2", Author: "mobe1969", AudioTypes: []string{"Atmos"}, Language: "English"},
	}
	if r := Select(File{Codec: "Atmos"}, es, defaultSettings(), nil); r.Chosen.ID != "2" {
		t.Fatalf("got %s", r.Chosen.ID)
	}
	if r := Select(File{Codec: "Atmos", Languages: []string{"Japanese"}}, es, defaultSettings(), nil); r.Chosen.ID != "1" {
		t.Fatalf("got %s", r.Chosen.ID)
	}
}

func TestCodecAlternativesAndPlaceholder(t *testing.T) {
	es := []Entry{
		{ID: "1", Author: "aron7awol", AudioTypes: []string{"Atmos"}, Filters: nil},
		{ID: "2", Author: "aron7awol", AudioTypes: []string{"TrueHD 7.1"}, Filters: []json.RawMessage{}},
	}
	r := Select(File{CodecAlternatives: []string{"TrueHD 7.1", "Atmos"}, Languages: english()}, es, defaultSettings(), nil)
	if r.Status != StatusLoads || r.Chosen.ID != "1" || r.Codec != "Atmos" {
		t.Fatalf("got %s %v %s", r.Status, r.Chosen, r.Codec)
	}
}

func TestTVEpisodes(t *testing.T) {
	es := []Entry{
		{ID: "s", Author: "aron7awol", AudioTypes: []string{"DD+ Atmos"}, Season: "1", ContentType: "TV"},
		{ID: "e", Author: "mobe1969", AudioTypes: []string{"DD+ Atmos"}, Season: "1", Episodes: "1,2", ContentType: "TV"},
		{ID: "x", Author: "aron7awol", AudioTypes: []string{"DD+ Atmos"}, Season: "2", ContentType: "TV"},
	}
	f := File{Codec: "DD+ Atmos", Languages: english(), Season: 1, Episode: 2}
	if r := Select(f, es, defaultSettings(), nil); r.Chosen.ID != "e" {
		t.Fatalf("episode-specific should win: %v", r.Chosen.ID)
	}
	f.Episode = 3
	if r := Select(f, es, defaultSettings(), nil); r.Chosen.ID != "s" {
		t.Fatalf("season-wide: %v", r.Chosen.ID)
	}
}

func TestSeasonField(t *testing.T) {
	cases := map[string]struct {
		season int
		eps    []int
	}{
		"1": {1, nil}, "02": {2, nil}, "02E01": {2, []int{1}}, "1E1, 3-5": {1, []int{1, 3, 4, 5}},
		"01E03-E05": {1, []int{3, 4, 5}}, "S01E02": {1, []int{2}}, "2 -- Episodes 1-3": {2, []int{1, 2, 3}},
	}
	for in, want := range cases {
		s, eps, ok := parseSeason(in)
		if !ok || s != want.season || len(eps) != len(want.eps) {
			t.Errorf("%q: %d %v %v", in, s, eps, ok)
			continue
		}
		for _, n := range want.eps {
			if !eps[n] {
				t.Errorf("%q: missing episode %d", in, n)
			}
		}
	}
	// Loki season 1 Atmos: remixmark's season 2 episode BEQs don't apply; kaelaria's season 1 does
	es := []Entry{
		{ID: "r1", Author: "remixmark", AudioTypes: []string{"Atmos"}, Season: "02E01", ContentType: "TV"},
		{ID: "k1", Author: "kaelaria", AudioTypes: []string{"Atmos", "DD+ Atmos"}, Season: "01", ContentType: "TV"},
	}
	r := Select(File{Codec: "Atmos", Languages: english(), Season: 1, Episode: 3}, es, defaultSettings(), nil)
	if r.Status != StatusLoads || r.Chosen.ID != "k1" {
		t.Fatalf("got %s %v", r.Status, r.Chosen)
	}
}

func TestTitleBlock(t *testing.T) {
	e := Entry{ID: "lw", Author: "mikejl", Edition: "Directors Cut", AudioTypes: FlexList{"Atmos"}, Language: "English", Digest: "d"}
	s := defaultSettings()
	s.OfferCutForPlain = true
	plain := File{Codec: "Atmos", Languages: english()}
	d := &Decisions{TitleBlocks: map[string]string{"lw": "d"}}
	if r := Select(plain, []Entry{e}, s, d); r.Status != StatusNoMatch {
		t.Fatalf("blocked for this file: %s", r.Status)
	}
	// an updated BEQ (new digest) is offered again
	e.Digest = "d2"
	if r := Select(plain, []Entry{e}, s, d); r.Status != StatusHeld {
		t.Fatalf("updated BEQ: %s", r.Status)
	}
}

func TestOtherRestrictionWords(t *testing.T) {
	for w, want := range map[string]bool{
		"UHD ONLY":                       false,
		"UHD only (bonus disc excluded)": false,
		"UHD only - US release":          true,
		"DO NOT USE WITH BLU-RAY. Lossy Streamed Atmos only":  true,
		"German UHD / BR only. DO NOT USE ON Well-Go Blu-Ray": true,
		"UHD only, skip the first 30 seconds":                 true,
	} {
		if got := hasOtherRestriction(w); got != want {
			t.Errorf("%q: %v", w, got)
		}
	}
}

func TestEpisodeRangeLimits(t *testing.T) {
	if n := len(parseEpisodes("1-999999999")); n != 0 {
		t.Fatalf("huge range listed %d episodes", n)
	}
	if n := len(parseEpisodes("9-2")); n != 0 {
		t.Fatalf("backwards range listed %d", n)
	}
	if n := len(parseEpisodes("E01-E05, 7")); n != 6 {
		t.Fatalf("normal range: %d", n)
	}
}

// UHD label no longer beats author order; a big curve gap between the two holds the pair for a pick
// (real catalogue entries with their real filters)
func TestResolutionLabelAndCurveSafeguard(t *testing.T) {
	b, err := os.ReadFile("testdata/curve_pairs.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []Entry
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	pick := func(title string) []Entry {
		out := []Entry{}
		for _, e := range all {
			if e.Title == title {
				out = append(out, e)
			}
		}
		return out
	}
	s := defaultSettings()
	s.HoldAI = false // remixmark's entries are not AI-made here; keep the test about the rule

	// American Sniper: curves 0.3 dB apart, so author order: aron's blank
	as := File{Codec: "Atmos", Resolution: "uhd", Languages: english()}
	r := Select(as, pick("American Sniper"), s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("American Sniper: %s %v %s", r.Status, r.Chosen, r.Why)
	}
	if g, ok := curveGap(pick("American Sniper")[0], pick("American Sniper")[1]); !ok || g > 1 {
		t.Fatalf("American Sniper gap %.1f %v", g, ok)
	}

	// Fight Club: 16 dB apart, so the pair waits for a pick
	fc := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}
	r = Select(fc, pick("Fight Club"), s, nil)
	if r.Status != StatusHeld || r.Held.Hold.Kind != HoldUHDMix || len(r.Ties) != 2 || !strings.Contains(r.Why, "differ by 16 dB") {
		t.Fatalf("Fight Club: %s %s %d", r.Status, r.Why, len(r.Ties))
	}
	// picking remixmark's loads it; picking aron's loads his
	for _, want := range []string{"remixmark", "aron7awol"} {
		var e Entry
		for _, x := range pick("Fight Club") {
			if x.Author == want {
				e = x
			}
		}
		d := &Decisions{ByEntry: map[string]Decision{e.ID: {Digest: e.Digest, Approved: true}}}
		r = Select(fc, pick("Fight Club"), s, d)
		if r.Status != StatusLoads || r.Chosen.Author != want {
			t.Fatalf("picked %s: %s %v", want, r.Status, r.Chosen)
		}
	}
	// a Blu-ray file: the UHD-labelled one ranks below (label against it), no safeguard
	bd := fc
	bd.Resolution = "1080p"
	if r = Select(bd, pick("Fight Club"), s, nil); r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("Blu-ray file: %s %v", r.Status, r.Chosen)
	}
}

// Season 0 specials (Owen's Band of Brothers S00E03/S00E99 documentaries, The Pacific S00E99): only a BEQ made for
// season 0 loads on its own; a BEQ for the whole series or all of another season waits for review; a BEQ for
// particular episodes of another season never applies
func TestSeasonZeroSpecials(t *testing.T) {
	series := Entry{ID: "bob-aron", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 5.1"}, ContentType: "TV", Digest: "a"}
	s1 := Entry{ID: "bob-mobe-e3", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "1", Episodes: "3", ContentType: "TV", Digest: "b"}
	s0 := Entry{ID: "bob-s0", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "0", ContentType: "TV", Digest: "c"}
	s0e99 := Entry{ID: "bob-s0e99", Author: "t1g8rsfan", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "00E99", ContentType: "TV", Digest: "d"}
	special := File{Codec: "DTS-HD MA 5.1", Languages: english(), Season: 0, Episode: 3, Special: true}

	r := Select(special, []Entry{series, s1}, defaultSettings(), nil)
	if r.Status != StatusHeld || r.Held == nil || r.Held.Entry.ID != "bob-aron" || r.Held.Hold.Kind != HoldSpecial {
		t.Fatalf("series BEQ on a special: %s %+v", r.Status, r.Held)
	}
	for _, c := range r.Candidates {
		if c.Entry.ID == "bob-mobe-e3" && (c.OK || !strings.Contains(c.Reason, "season 0 special")) {
			t.Fatalf("season 1 episode BEQ offered for a special: %+v", c)
		}
	}
	if r := Select(special, []Entry{s1}, defaultSettings(), nil); r.Status != StatusNoMatch {
		t.Fatalf("only another season's episode BEQ: %s", r.Status)
	}
	// Owen's real case: aron7awol's Band of Brothers BEQ is for all of season 1: offered for review, not loaded
	s1all := Entry{ID: "bob-aron-s1", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "1", ContentType: "TV", Digest: "e"}
	r = Select(special, []Entry{s1all, s1}, defaultSettings(), nil)
	if r.Status != StatusHeld || r.Held == nil || r.Held.Entry.ID != "bob-aron-s1" || r.Held.Hold.Kind != HoldSpecial || !strings.Contains(r.Held.Hold.Text, "season 1") {
		t.Fatalf("season-1-wide BEQ on a special: %s %+v", r.Status, r.Held)
	}
	if r := Select(special, []Entry{series, s1, s0}, defaultSettings(), nil); r.Status != StatusLoads || r.Chosen.ID != "bob-s0" {
		t.Fatalf("season 0 BEQ should load: %s %v", r.Status, r.Chosen)
	}
	// a season 0 BEQ for episode 99 doesn't fit S00E03; it does fit S00E99 and beats a season-0-wide one
	if r := Select(special, []Entry{s0e99}, defaultSettings(), nil); r.Status != StatusNoMatch {
		t.Fatalf("S00E99 BEQ on S00E03: %s", r.Status)
	}
	e99 := special
	e99.Episode = 99
	if r := Select(e99, []Entry{s0, s0e99}, defaultSettings(), nil); r.Status != StatusLoads || r.Chosen.ID != "bob-s0e99" {
		t.Fatalf("S00E99: %s %v", r.Status, r.Chosen)
	}
	// an approval of the series BEQ (e.g. from a tie) is honoured
	d := &Decisions{ByEntry: map[string]Decision{"bob-aron": {Digest: "a", Approved: true}}}
	if r := Select(special, []Entry{series}, defaultSettings(), d); r.Status != StatusLoads {
		t.Fatalf("approved: %s", r.Status)
	}
	// a blocked special (this file only) doesn't load
	if r := Select(special, []Entry{series}, defaultSettings(), &Decisions{TitleBlocks: map[string]string{"bob-aron": "a"}}); r.Status == StatusLoads {
		t.Fatalf("blocked special loaded")
	}
	// regular episodes are unchanged: the series BEQ still loads for S01E01 with no review
	if r := Select(File{Codec: "DTS-HD MA 5.1", Languages: english(), Season: 1, Episode: 1}, []Entry{series}, defaultSettings(), nil); r.Status != StatusLoads {
		t.Fatalf("regular episode: %s", r.Status)
	}
	// unknown season (0, not a special) is unchanged too
	if r := Select(File{Codec: "DTS-HD MA 5.1", Languages: english()}, []Entry{series}, defaultSettings(), nil); r.Status != StatusLoads {
		t.Fatalf("unknown season: %s", r.Status)
	}
}

// a file with no edition isn't asked "is your file that edition?" when the library has that edition as its own file
func TestCutForPlainNotOfferedWhenOwned(t *testing.T) {
	dc := Entry{ID: "dc", Title: "Lethal Weapon", Year: 1987, Author: "aron7awol", Edition: "Directors Cut", AudioTypes: FlexList{"Atmos"}, Language: "English", Digest: "x"}
	plain := File{Codec: "Atmos", Resolution: "uhd", Languages: english()}
	s := defaultSettings()
	s.OfferCutForPlain = true
	r := Select(plain, []Entry{dc}, s, &Decisions{OwnedEditions: []string{"Director's Cut"}})
	if r.Status != StatusNoMatch || !strings.HasSuffix(r.Why, `made for the "Directors Cut", which you have as a separate file`) {
		t.Fatalf("owned edition: %s %q", r.Status, r.Why)
	}

	// another edition in the library doesn't count: still offered
	if r = Select(plain, []Entry{dc}, s, &Decisions{OwnedEditions: []string{"Extended"}}); r.Status != StatusHeld || r.Held.Hold.Kind != HoldCutForPlain {
		t.Fatalf("other edition owned: %s %+v", r.Status, r.Held)
	}
	// a theatrical copy elsewhere doesn't count either
	if r = Select(plain, []Entry{dc}, s, &Decisions{OwnedEditions: []string{"Theatrical"}}); r.Status != StatusHeld {
		t.Fatalf("theatrical owned: %s", r.Status)
	}
	// the Director's Cut file itself still loads it
	file := plain
	file.Edition = "Director's Cut"
	if r = Select(file, []Entry{dc}, s, &Decisions{OwnedEditions: []string{""}}); r.Status != StatusLoads {
		t.Fatalf("dc file: %s %s", r.Status, r.Why)
	}
}

func TestEditionWording(t *testing.T) {
	for in, want := range map[string]string{"Extended": "Extended edition", "Extended Edition": "Extended Edition", "Director's Cut": "Director's Cut", "Minus Color Edition": "Minus Color Edition", "Unrated": "Unrated edition"} {
		if got := editionPhrase(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if got := quotedEdition("Extended Cut"); got != `"Extended Cut"` {
		t.Error(got)
	}
	if got := quotedEdition("Unrated"); got != `"Unrated" edition` {
		t.Error(got)
	}
	if got := ownedReason("Unrated Cut", "Unrated"); got != `made for the "Unrated Cut", which you have as a separate file ("Unrated")` {
		t.Error(got)
	}
}

// real catalogue entries: the UHD trust line, a UHD mark read from the note, and identical filters
func TestUHDTrustLineAndSameFilters(t *testing.T) {
	b, err := os.ReadFile("testdata/trust_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []Entry
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	pick := func(title string) []Entry {
		out := []Entry{}
		for _, e := range all {
			if e.Title == title {
				out = append(out, e)
			}
		}
		return out
	}
	trusted := []string{"aron7awol", "t1g8rsfan", "mobe1969", "mikejl", "kaelaria"}
	s := defaultSettings()
	s.HoldAI = false
	s.UHDTrusted = trusted

	// Fight Club 4K: t1g8rsfan's BEQ says "Ultra HD Blu-ray" only in its note; it beats aron7awol's unmarked one
	fc := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}
	r := Select(fc, pick("Fight Club"), s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "t1g8rsfan" || r.Why != "UHD BEQ from a trusted author" {
		t.Fatalf("Fight Club 4K, trusted: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	// on a 1080p file the UHD mark counts against it: aron7awol's unmarked BEQ
	r = Select(File{Codec: "DTS-HD MA 5.1", Resolution: "1080p", Languages: english()}, pick("Fight Club"), s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("Fight Club 1080p: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	// no one trusted: author order (aron7awol); the safeguard compares him with the highest UHD-marked BEQ,
	// t1g8rsfan's, whose curve is close (so no hold)
	s.UHDTrusted = nil
	r = Select(fc, pick("Fight Club"), s, nil)
	var aron, tig Entry
	for _, e := range pick("Fight Club") {
		switch e.Author {
		case "aron7awol":
			aron = e
		case "t1g8rsfan":
			tig = e
		}
	}
	gap, ok := curveGap(aron, tig)
	if !ok || r.Status != StatusLoads || r.Chosen.Author != "aron7awol" || gap > curveGapLimit {
		t.Fatalf("Fight Club 4K, no trust: %s %v %q gap %.1f", r.Status, r.Chosen, r.Why, gap)
	}
	// trusted only down to aron7awol: remixmark's UHD BEQ never wins on its own
	s.UHDTrusted = []string{"aron7awol"}
	r = Select(fc, pick("Fight Club"), s, nil)
	if r.Status == StatusLoads && r.Chosen.Author == "remixmark" {
		t.Fatalf("remixmark won: %q", r.Why)
	}

	// Twister 4K Atmos: kaelaria's UHD BEQ (above the line) beats the unmarked ones; her "Blu-Ray" one drops
	s.UHDTrusted = trusted
	tw := File{Codec: "Atmos", Resolution: "uhd", Languages: english()}
	r = Select(tw, pick("Twister"), s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "kaelaria" || r.Chosen.Edition != "UHD" {
		t.Fatalf("Twister 4K: %s %v %q", r.Status, r.Chosen, r.Why)
	}

	// Close Encounters Director's Cut: mobe1969's "Director's Cut" and "DC+SE+TC" have the same filters: no tie
	ce := File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Edition: "Director's Cut", Languages: english()}
	r = Select(ce, pick("Close Encounters of the Third Kind"), s, nil)
	if r.Status != StatusLoads {
		t.Fatalf("Close Encounters DC: %s %q", r.Status, r.Why)
	}
	same := 0
	for _, c := range r.Candidates {
		if c.Reason == "same filters as the chosen BEQ" {
			same++
		}
	}
	if same != 1 {
		t.Fatalf("Close Encounters: %d marked as the same filters", same)
	}
	if r.Why != "Only BEQ for this track (listed under several labels)" {
		t.Fatalf("Close Encounters DC why: %q", r.Why)
	}
	// the plain file: "DC+SE+TC" and "Theatrical Cut" are the same filters too
	r = Select(File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}, pick("Close Encounters of the Third Kind"), s, nil)
	if r.Status != StatusLoads || r.Why != "Only BEQ for this track (listed under several labels)" {
		t.Fatalf("Close Encounters plain: %s %q", r.Status, r.Why)
	}
}

func TestNoMatchWording(t *testing.T) {
	ep := []Entry{{ID: "e1", Title: "Show", Author: "aron7awol", AudioTypes: []string{"Atmos"}, Season: "1", Episodes: "2", Digest: "d"}}
	r := Select(File{Codec: "Atmos", Season: 1, Episode: 3, Languages: english()}, ep, defaultSettings(), nil)
	if r.Status != StatusNoMatch || r.Why != "No BEQ for this episode" {
		t.Fatalf("episode: %s %q", r.Status, r.Why)
	}
	ed := []Entry{
		{ID: "r1", Title: "Apocalypse Now", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 5.1"}, Edition: "Redux", Digest: "d"},
		{ID: "r2", Title: "Apocalypse Now", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Edition: "Redux", Digest: "d"},
	}
	r = Select(File{Codec: "DTS-HD MA 5.1", Edition: "Final Cut", Languages: english()}, ed, defaultSettings(), nil)
	if r.Status != StatusNoMatch || r.Why != "No BEQ for this edition (only for: Redux)" {
		t.Fatalf("edition: %s %q", r.Status, r.Why)
	}
}

// a "Blu-ray" note on a 4K file counts against the BEQ, like a "Blu-ray" edition label
func TestNoteResolution(t *testing.T) {
	for note, want := range map[string]string{
		"Ultra HD Blu-ray™": "uhd", "UHD Release": "uhd", "4K remaster": "uhd", "Blu-ray": "1080p", "BD": "1080p",
		"Dialnorm Compensation: 4dB": "", "AI Created": "", "": "",
	} {
		if got := noteResolution(note); got != want {
			t.Errorf("%q: %q, want %q", note, got, want)
		}
	}
	es := []Entry{
		{ID: "a", Title: "X", Author: "aron7awol", AudioTypes: []string{"Atmos"}, Note: "Blu-ray", Digest: "d"},
		{ID: "m", Title: "X", Author: "mobe1969", AudioTypes: []string{"Atmos"}, Digest: "d"},
	}
	r := Select(File{Codec: "Atmos", Resolution: "uhd", Languages: english()}, es, defaultSettings(), nil)
	if r.Status != StatusLoads || r.Chosen.Author != "mobe1969" {
		t.Fatalf("Blu-ray note on a 4K file: %s %v", r.Status, r.Chosen)
	}
}

// the trust line for Blu-ray files: a BEQ marked Blu-ray (note) from a trusted author beats an unmarked one
func TestBluRayTrustLine(t *testing.T) {
	es := []Entry{
		{ID: "a", Title: "Pirates", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 7.1"}, Digest: "d"},
		{ID: "k", Title: "Pirates", Author: "kaelaria", AudioTypes: []string{"DTS-HD MA 7.1"}, Note: "Blu-ray", Digest: "d"},
	}
	bd := File{Codec: "DTS-HD MA 7.1", Resolution: "1080p", Languages: english()}
	s := defaultSettings()
	s.UHDTrusted = []string{"aron7awol", "t1g8rsfan", "mobe1969", "mikejl", "kaelaria"}
	r := Select(bd, es, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "kaelaria" || r.Why != "Blu-ray BEQ from a trusted author" {
		t.Fatalf("trusted Blu-ray: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	// below the line: author order (these entries have no filters, so no curve check)
	s.UHDTrusted = []string{"aron7awol"}
	r = Select(bd, es, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("untrusted Blu-ray: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	// a 4K file: the Blu-ray mark counts against kaelaria's BEQ
	s.UHDTrusted = []string{"aron7awol", "kaelaria"}
	r = Select(File{Codec: "DTS-HD MA 7.1", Resolution: "uhd", Languages: english()}, es, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "aron7awol" {
		t.Fatalf("4K: %s %v %q", r.Status, r.Chosen, r.Why)
	}
}

// VisionQuest (real catalogue entries): remixmark's AI-made episode BEQs used to beat mikejl's hand-made season BEQ
// on the episode rung and then sit held; with AI-made BEQs held, the hand-made one wins outright
func TestHandMadeBeatsAIEpisode(t *testing.T) {
	b, err := os.ReadFile("testdata/trust_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var all, vq []Entry
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if e.Title == "VisionQuest" {
			vq = append(vq, e)
		}
	}
	if len(vq) != 4 {
		t.Fatalf("want 4 VisionQuest entries, got %d", len(vq))
	}
	ep := File{Codec: "DD+ Atmos", Resolution: "uhd", Languages: english(), Season: 1, Episode: 1}
	s := defaultSettings()
	s.HoldAI = true
	r := Select(ep, vq, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "mikejl" || r.Why != "Hand-made BEQ (the others are AI-made)" {
		t.Fatalf("held AI: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	for _, c := range r.Candidates {
		if c.Entry.Author == "remixmark" && c.OK && c.Reason != "lost on hand-made" {
			t.Fatalf("remixmark reason %q", c.Reason)
		}
	}
	// with AI-made BEQs treated like any BEQ, the episode-specific one wins again
	s.HoldAI = false
	r = Select(ep, vq, s, nil)
	if r.Status != StatusLoads || r.Chosen.Author != "remixmark" || r.Why != "Episode-specific BEQ" {
		t.Fatalf("AI not held: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	// only AI-made BEQs fit: still held for approval
	s.HoldAI = true
	var ai []Entry
	for _, e := range vq {
		if e.Author == "remixmark" {
			ai = append(ai, e)
		}
	}
	r = Select(ep, ai, s, nil)
	if r.Status != StatusHeld {
		t.Fatalf("AI only: %s %q", r.Status, r.Why)
	}
}

// ezBEQ renumbers entries on every catalogue update (the IDs on Owen's Tower changed from …602c9c8_1751 to
// …a7b0ea5_1751 on Dec 14): decisions, blocks, fixes and Manual Overrides follow the digest to the new ID
func TestDecisionsSurviveRenumbering(t *testing.T) {
	ff := []json.RawMessage{json.RawMessage(`{"type":"LowShelf","freq":20,"gain":5,"q":0.7}`)}
	sword := []Entry{{ID: "new_13409", Title: "The Sword in the Stone", Author: "remixmark", AudioTypes: []string{"DTS-HD MA 5.1"}, Note: "AI Created", Digest: "sw", Filters: ff}}
	file := File{Codec: "DTS-HD MA 5.1", Languages: english()}
	s := defaultSettings()
	s.HoldAI = true
	d := &Decisions{ByEntry: map[string]Decision{"old_13406": {Approved: false, Digest: "sw"}}}
	if r := Select(file, sword, s, d); r.Status != StatusNoMatch || r.Candidates[0].Reason != "blocked by you" {
		t.Fatalf("block lost on renumbering: %s %q", r.Status, r.Why)
	}
	d = &Decisions{ByEntry: map[string]Decision{"old_13406": {Approved: true, Digest: "sw"}}}
	if r := Select(file, sword, s, d); r.Status != StatusLoads {
		t.Fatalf("approval lost on renumbering: %s %q", r.Status, r.Why)
	}
	// an author update (new digest) still asks again
	d = &Decisions{ByEntry: map[string]Decision{"old_13406": {Approved: true, Digest: "older"}}}
	if r := Select(file, sword, s, d); r.Status != StatusHeld {
		t.Fatalf("updated BEQ not asked again: %s %q", r.Status, r.Why)
	}

	two := []Entry{
		{ID: "new_1", Title: "Heat", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 5.1"}, Digest: "a", Filters: ff},
		{ID: "new_2", Title: "Heat", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Digest: "m", Filters: ff},
	}
	d = &Decisions{Override: &Override{Mode: OverridePin, EntryID: "old_2", Digest: "m"}}
	if r := Select(file, two, defaultSettings(), d); r.Status != StatusOverridden || r.Chosen.Author != "mobe1969" {
		t.Fatalf("Manual Override lost on renumbering: %s %v", r.Status, r.Chosen)
	}
	d = &Decisions{Fixes: []Fix{{EntryID: "old_1", Digest: "a", Kind: FixExclude, Enabled: true}}}
	if r := Select(file, two, defaultSettings(), d); r.Status != StatusLoads || r.Chosen.Author != "mobe1969" {
		t.Fatalf("correction lost on renumbering: %s %v", r.Status, r.Chosen)
	}
}

// Band of Brothers "He Has Seen War" (Owen's Tower, Dec 14): blocking aron7awol's season 1 BEQ for the special
// brought up mobe1969's, then halcyon888's. "No" to the question covers every BEQ that asks it for this file.
func TestTitleBlockCoversTheQuestion(t *testing.T) {
	ff := []json.RawMessage{json.RawMessage(`{"type":"LowShelf","freq":20,"gain":5,"q":0.7}`)}
	bob := []Entry{
		{ID: "a", Title: "Band of Brothers", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "1", Digest: "da", Filters: ff},
		{ID: "m", Title: "Band of Brothers", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "1", Digest: "dm", Filters: ff},
		{ID: "h", Title: "Band of Brothers", Author: "halcyon888", AudioTypes: []string{"DTS-HD MA 5.1"}, Season: "1", Digest: "dh", Filters: ff},
	}
	special := File{Codec: "DTS-HD MA 5.1", Season: 0, Episode: 1, Special: true, Languages: english()}
	if r := Select(special, bob, defaultSettings(), nil); r.Status != StatusHeld {
		t.Fatalf("special not held: %s %q", r.Status, r.Why)
	}
	d := &Decisions{TitleBlocks: map[string]string{"a": "da"}, TitleBlockedKinds: map[HoldKind]bool{HoldSpecial: true}}
	r := Select(special, bob, defaultSettings(), d)
	if r.Status != StatusNoMatch {
		t.Fatalf("another author's season BEQ came up for the special: %s %q", r.Status, r.Why)
	}

	cr := []Entry{
		{ID: "a", Title: "Casino Royale", Author: "aron7awol", AudioTypes: []string{"DTS-HD MA 5.1"}, Digest: "da", Filters: ff},
		{ID: "m", Title: "Casino Royale", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Digest: "dm", Filters: ff},
		{ID: "x", Title: "Casino Royale", Author: "kaelaria", AudioTypes: []string{"DTS-HD MA 5.1"}, Edition: "Extended", Digest: "dx", Filters: ff},
	}
	ext := File{Codec: "DTS-HD MA 5.1", Edition: "Extended Edition", Languages: english()}
	d = &Decisions{TitleBlocks: map[string]string{"a": "da"}, TitleBlockedKinds: map[HoldKind]bool{HoldBlankEdition: true}}
	r = Select(ext, cr, defaultSettings(), d)
	if r.Status != StatusLoads || r.Chosen.Author != "kaelaria" {
		t.Fatalf("a BEQ made for the edition should still load: %s %v %q", r.Status, r.Chosen, r.Why)
	}
	r = Select(ext, cr[:2], defaultSettings(), d)
	if r.Status != StatusNoMatch {
		t.Fatalf("another blank BEQ came up for the edition: %s %q", r.Status, r.Why)
	}
}

// Home Alone (1990), mobe1969, with the warning as the author wrote it: a UHD note, so it loads on Owen's 4K file
// when resolution notes are approved, and is turned down on a Blu-ray
func TestHomeAloneUHDWarning(t *testing.T) {
	ff := []json.RawMessage{json.RawMessage(`{"type":"LowShelf","freq":20,"gain":5,"q":0.7}`)}
	ha := []Entry{{ID: "h", Title: "Home Alone", Author: "mobe1969", AudioTypes: []string{"DTS-HD MA 5.1"}, Digest: "a1ec7265",
		Warnings: FlexList{"UHD ONLY - DO NOT USE ON BLU-RAY"}, Filters: ff}}
	if c := categorize("UHD ONLY - DO NOT USE ON BLU-RAY"); c != WarnResolution {
		t.Fatalf("category %v", c)
	}
	s := defaultSettings()
	s.ApproveResolutionNotes = true
	if r := Select(File{Codec: "DTS-HD MA 5.1", Resolution: "uhd", Languages: english()}, ha, s, nil); r.Status != StatusLoads {
		t.Fatalf("4K file: %s %q", r.Status, r.Why)
	}
	if r := Select(File{Codec: "DTS-HD MA 5.1", Resolution: "1080p", Languages: english()}, ha, s, nil); r.Status == StatusLoads {
		t.Fatalf("Blu-ray file loaded a UHD-only BEQ: %q", r.Why)
	}
}
