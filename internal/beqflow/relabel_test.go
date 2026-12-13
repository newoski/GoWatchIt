package beqflow

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/config"
)

func TestQueueTitle(t *testing.T) {
	ep := func(title, parent string, se, e int) Subject {
		return Subject{Kind: KindEpisode, Title: title, Parent: parent, File: beq.File{Season: se, Episode: e}}
	}
	cases := []struct {
		s    Subject
		want string
	}{
		{ep("Band of Brothers S01E01 · Currahee", "Band of Brothers", 1, 1), "Band of Brothers · 101 · Currahee"},
		{ep("Band of Brothers · Episode 3", "Band of Brothers", 0, 3), "Band of Brothers · Specials · Episode 3"},
		{Subject{Kind: KindEpisode, Title: "Band of Brothers · Episode 3", Parent: "Band of Brothers", FileName: "Band.of.Brothers.S00E03.We.Stand.Alone.Together-.The.Men.of.Easy.Company.BluRay.1080p.Remux.DTS-HD.MA.5.1.mkv", File: beq.File{Season: 0, Episode: 3}}, "Band of Brothers · Specials · We Stand Alone Together: The Men of Easy Company"},
		{Subject{Kind: KindEpisode, Title: "The Pacific · Episode 99", Parent: "The Pacific", FileName: "The.Pacific.S00E99.He.Has.Seen.War.BluRay-1080p.Remux.DTS-HD.MA.5.1.mkv", File: beq.File{Season: 0, Episode: 99}}, "The Pacific · Specials · He Has Seen War"},
		{Subject{Kind: KindEpisode, Title: "Band of Brothers · Episode 2", Parent: "Band of Brothers", FileName: "Band.of.Brothers.S00E02.Behind.the.Scenes.-.The.Making.of.Band.of.Brothers.Unknown.AC3.2.0.mkv", File: beq.File{Season: 0, Episode: 2}}, "Band of Brothers · Specials · Behind the Scenes - The Making of Band of Brothers"},
		{Subject{Kind: KindEpisode, Title: "Band of Brothers · Episode 4", Parent: "Band of Brothers", FileName: "Band.of.Brothers.S00E04.Ron.Livingston's.Video.Diaries.Unknown.AC3.2.0.mkv", File: beq.File{Season: 0, Episode: 4}}, "Band of Brothers · Specials · Ron Livingston's Video Diaries"},
		{Subject{Kind: KindEpisode, Title: "Backup · Episode 10", Parent: "Backup", FileName: "Lost.S00E10.Destiny.Calls.SDTV.AC3.5.1.divx", File: beq.File{Season: 0, Episode: 10}}, "Backup · Specials · Destiny Calls"},
		{Subject{Kind: KindEpisode, Title: "Backup · Episode 101", Parent: "Backup", FileName: "Lost.S00E101.Official.Lost.Podcast.mp4", File: beq.File{Season: 0, Episode: 101}}, "Backup · Specials · Official Lost Podcast"},
		{Subject{Kind: KindEpisode, Title: "Show · Episode 5", Parent: "Show", FileName: "Show.S00E05.mkv", File: beq.File{Season: 0, Episode: 5}}, "Show · Specials · Episode 5"},
		{Subject{Kind: KindEpisode, Title: "Battlestar Galactica (2003) - S00E34 - Razor Webisode 2  - The Hangar", Parent: "Battlestar Galactica", File: beq.File{Season: 0, Episode: 34}}, "Battlestar Galactica · Specials · Razor Webisode 2 - The Hangar"},
		{Subject{Kind: KindEpisode, Title: "Battlestar Galactica (2003) - The Resistance Webisodes (Combined)", Parent: "Battlestar Galactica", File: beq.File{Season: 0, Episode: 24}}, "Battlestar Galactica · Specials · The Resistance Webisodes (Combined)"},
		{Subject{Kind: KindEpisode, Title: "Show · The Real Name", Parent: "Show", FileName: "Show.S00E06.Other.Name.mkv", File: beq.File{Season: 0, Episode: 6}}, "Show · Specials · The Real Name"},
		{Subject{Kind: KindEpisode, Title: "Show S01E05 · Episode 5", Parent: "Show", FileName: "Show.S01E05.mkv", File: beq.File{Season: 1, Episode: 5}}, "Show · 105 · Episode 5"},
		{Subject{Kind: KindEpisode, Title: "Friends S09E24 · Episode 24", Parent: "Friends", FileName: "Friends.S09E23-E24.The.One.in.Barbados.Bluray-1080p.Remux.AC3.5.1.mkv", File: beq.File{Season: 9, Episode: 24}}, "Friends · 924 · The One in Barbados"},
		{Subject{Kind: KindEpisode, Title: "Bad Batch S03E02 · Episode 2", Parent: "Bad Batch", FileName: "Star.Wars-.The.Bad.Batch.S03E02.Paths.Unknown.WEB-DL.2160p.mkv", File: beq.File{Season: 3, Episode: 2}}, "Bad Batch · 302 · Paths Unknown"},
		{ep("Game of Thrones S08E06 · The Iron Throne", "Game of Thrones", 8, 6), "Game of Thrones · 806 · The Iron Throne"},
		{ep("Star Trek S10E05 · Name", "Star Trek", 10, 5), "Star Trek · 1005 · Name"},
		{ep("Daredevil Born Again S01E02 · Daredevil: Born Again: Optics", "Daredevil Born Again", 1, 2), "Daredevil Born Again · 102 · Optics"},
		{ep("Hawkeye: Echoes", "Hawkeye", 1, 3), "Hawkeye · 103 · Echoes"},
		{ep("Loki S02E04", "Loki", 2, 4), "Loki · 204 · Loki S02E04"},
		{Subject{Kind: KindEpisode, Title: "VisionQuest", Parent: "VisionQuest", FileName: "VisionQuest.107.Immolation.WEB-DL.2160p.HDR.EAC3.Atmos.5.1.mkv", File: beq.File{Season: 1, Episode: 7}}, "VisionQuest · 107 · Immolation"},
		{Subject{Kind: KindEpisode, Title: "Agatha All Along", Parent: "Agatha All Along", FileName: "Agatha.All.Along.101.Seekest.Thou.The.Road.mkv", File: beq.File{Season: 1, Episode: 1}}, "Agatha All Along · 101 · Seekest Thou The Road"},
		{Subject{Kind: KindEpisode, Title: "Show", Parent: "Show", FileName: "Show - S02E03 - The Name - 1080p.mkv", File: beq.File{Season: 2, Episode: 3}}, "Show · 203 · The Name"},
		{Subject{Kind: KindEpisode, Title: "Show", Parent: "Show", FileName: "Show.S02E03.mkv", File: beq.File{Season: 2, Episode: 3}}, "Show · 203"},
		{Subject{Kind: KindMovie, Title: "Heat"}, "Heat"},
	}
	for _, c := range cases {
		if got := QueueTitle(c.s); got != c.want {
			t.Errorf("%q: got %q, want %q", c.s.Title, got, c.want)
		}
	}
}

func TestOwnedEditionsFromLibrary(t *testing.T) {
	st := beqstore.Get()
	for _, v := range []MatchView{
		{Subject: Subject{TitleKey: "plex:7001", RatingKey: "7001", Title: "Lethal Weapon", Year: 1987, Kind: KindMovie, TMDB: "941"}},
		{Subject: Subject{TitleKey: "plex:7002", RatingKey: "7002", Title: "Lethal Weapon", Year: 1987, Kind: KindMovie, TMDB: "941", File: beq.File{Edition: "Director's Cut"}}},
		{Subject: Subject{TitleKey: "plex:7003", RatingKey: "7003", Title: "Other", Year: 1987, Kind: KindMovie, TMDB: "942", File: beq.File{Edition: "Extended"}}},
	} {
		v.Status, v.CheckedAt = beq.StatusNoMatch, time.Now().Unix()
		record(st, v)
	}
	forgetOwned()
	got := ownedEditions(st, Subject{TitleKey: "plex:7001", Title: "Lethal Weapon", Year: 1987, Kind: KindMovie, TMDB: "941"})
	if len(got) != 1 || got[0] != "Director's Cut" {
		t.Fatalf("plain file: %v", got)
	}
	// the Director's Cut file: the other file has no edition, nothing to report
	if got = ownedEditions(st, Subject{TitleKey: "plex:7002", Title: "Lethal Weapon", Year: 1987, Kind: KindMovie, TMDB: "941", File: beq.File{Edition: "Director's Cut"}}); len(got) != 0 {
		t.Fatalf("dc file: %v", got)
	}
	if got = ownedEditions(st, Subject{TitleKey: "x", Title: "Lethal Weapon", Kind: KindEpisode, TMDB: "941"}); got != nil {
		t.Fatalf("episodes don't count: %v", got)
	}
}

// a plain file whose only BEQ is for the edition the library has as another file: No match, not held
func TestEvaluateOwnedEdition(t *testing.T) {
	dc := beq.Entry{ID: "lw-dc", Title: "Lethal Weapon", Year: 1987, Author: "aron7awol", Edition: "Directors Cut", AudioTypes: beq.FlexList{"Atmos"}, Language: "English", Digest: "d1", TMDB: "9410"}
	ez := newFakeEz(t, []beq.Entry{dc})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", nil)
	st := beqstore.Get()
	record(st, MatchView{Subject: Subject{TitleKey: "plex:7102", RatingKey: "7102", Title: "Lethal Weapon", Year: 1987, Kind: KindMovie, TMDB: "9410", File: beq.File{Edition: "Director's Cut"}}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()})
	forgetOwned()
	c := ez.client(t)
	cfg := config.GetEZBeqConfig()
	cfg.OfferCutForPlain = true
	plain := Subject{TitleKey: "plex:7101", RatingKey: "7101", Title: "Lethal Weapon", Year: 1987, Kind: KindMovie, TMDB: "9410",
		File: beq.File{Codec: "Atmos", Resolution: "uhd", Languages: []string{"English"}}}
	v, err := Evaluate(c, st, cfg, plain)
	if err != nil || v.Status != beq.StatusNoMatch || !strings.Contains(v.Why, "separate file") {
		t.Fatalf("plain file with the DC owned: %v %s %q", err, v.Status, v.Why)
	}
}

// a BEQ found by hand and pinned is used even though the title's own search doesn't return it
func TestPinFoundBEQ(t *testing.T) {
	other := beq.Entry{ID: "found-1", Title: "Le Mans 66", Year: 2019, Author: "aron7awol", AudioTypes: beq.FlexList{"Atmos"}, Language: "English", Digest: "f1"}
	ez := newFakeEz(t, []beq.Entry{other})
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, "", nil)
	st := beqstore.Get()
	s := Subject{TitleKey: "plex:7201", RatingKey: "7201", Title: "Ford v Ferrari", Year: 2019, Kind: KindMovie,
		File: beq.File{Codec: "Atmos", Resolution: "uhd", Languages: []string{"English"}}}
	c := ez.client(t)
	cfg := config.GetEZBeqConfig()
	if v, _ := Evaluate(c, st, cfg, s); v.Status != beq.StatusNoMatch {
		t.Fatalf("before the pin: %s", v.Status)
	}
	if err := st.SetOverride(beqstore.OverrideRow{TitleKey: s.TitleKey, Mode: "pin", EntryID: "found-1", Digest: "f1", Title: s.Title, EntryTitle: "Le Mans 66"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Decide(other, true, other.Label()); err != nil {
		t.Fatal(err)
	}
	v, err := Evaluate(c, st, cfg, s)
	if err != nil || v.Status != beq.StatusOverridden || v.Chosen == nil || v.Chosen.ID != "found-1" {
		t.Fatalf("pinned found BEQ: %v %s %+v", err, v.Status, v.Chosen)
	}
	// the same with a TMDB id: the title's search runs (and finds nothing), the pin still adds the BEQ
	s2 := s
	s2.TitleKey, s2.RatingKey, s2.TMDB = "plex:7202", "7202", "359724"
	if err := st.SetOverride(beqstore.OverrideRow{TitleKey: s2.TitleKey, Mode: "pin", EntryID: "found-1", Digest: "f1", Title: s2.Title, EntryTitle: "Le Mans 66"}); err != nil {
		t.Fatal(err)
	}
	if v, err = Evaluate(c, st, cfg, s2); err != nil || v.Status != beq.StatusOverridden || v.Chosen.ID != "found-1" {
		t.Fatalf("with tmdb: %v %s", err, v.Status)
	}
	// back to automatic: the search error comes back for the title without a TMDB id
	_ = st.SetOverride(beqstore.OverrideRow{TitleKey: s.TitleKey, Mode: ""})
	_ = st.SetOverride(beqstore.OverrideRow{TitleKey: s2.TitleKey, Mode: ""})
	if v, err = Evaluate(c, st, cfg, s); err == nil || v.Status != beq.StatusNoMatch {
		t.Fatalf("after unpinning: %v %s", err, v.Status)
	}
}

// saved records written before the current wording are rewritten once: chosen labels, queue titles and labels
func TestRefreshSaved(t *testing.T) {
	st := beqstore.Get()
	_ = st.SetMeta("label_format", "1")
	e := beq.Entry{ID: "rs-1", Title: "Band of Brothers", Author: "mobe1969", AudioTypes: beq.FlexList{"DTS-HD MA 5.1"}, Language: "English", Digest: "r1"}
	movie := MatchView{Subject: Subject{TitleKey: "plex:7301", RatingKey: "7301", Title: "Some Film", Year: 2001, Kind: KindMovie},
		Status: beq.StatusLoads, Chosen: &e, ChosenText: "mobe1969 · blank · DTS-HD MA 5.1",
		Candidates: []beq.Candidate{{Entry: e, OK: true}}, CheckedAt: time.Now().Unix()}
	record(st, movie)
	special := Subject{TitleKey: "plex:7302", RatingKey: "7302", Title: "Band of Brothers · Episode 3", Kind: KindEpisode, Parent: "Band of Brothers", File: beq.File{Season: 0, Episode: 3}}
	held := beq.Candidate{Entry: e, Hold: &beq.Hold{Kind: beq.HoldSpecial, Text: "special"}}
	record(st, MatchView{Subject: special, Status: beq.StatusHeld, Held: &held, CheckedAt: time.Now().Unix()})
	if _, err := st.Enqueue(beqstore.QueueItem{EntryID: "rs-1", Digest: "r1", TitleKey: "plex:7302", Title: "Band of Brothers · Episode 3", Label: "mobe1969 · blank · DTS-HD MA 5.1", Kind: "special",
		Text: `Your file has no cut named; the only BEQ for its track is labelled "Final Cut". Is your file that cut?`}); err != nil {
		t.Fatal(err)
	}
	RefreshSaved(st)
	raw, err := st.Match("plex:7301")
	if err != nil {
		t.Fatal(err)
	}
	var v MatchView
	_ = json.Unmarshal(raw, &v)
	if v.ChosenText != "mobe1969 · DTS-HD MA 5.1" || !strings.Contains(string(raw), `"label":"mobe1969 · DTS-HD MA 5.1"`) {
		t.Fatalf("match record: %q / %s", v.ChosenText, raw)
	}
	it, err := st.QueueItemFor("rs-1", "r1", "plex:7302")
	if err != nil || it == nil || it.Title != "Band of Brothers · Specials · Episode 3" || it.Label != "mobe1969 · DTS-HD MA 5.1" ||
		it.Text != `Your file doesn't name an edition; the only BEQ for its track is for the "Final Cut". Is your file that edition?` {
		t.Fatalf("queue item: %v %+v", err, it)
	}
	if st.Meta("label_format") != labelFormat {
		t.Fatal("format not recorded")
	}
	// runs once: a record saved afterwards in the old wording is left alone
	movie.ChosenText = "old"
	record(st, movie)
	RefreshSaved(st)
	raw, _ = st.Match("plex:7301")
	_ = json.Unmarshal(raw, &v)
	if v.ChosenText != "old" {
		t.Fatalf("second run rewrote: %q", v.ChosenText)
	}
}

func TestNewWording(t *testing.T) {
	cases := map[string]string{
		`Your file has no cut named; the only BEQ for its track is labelled "Directors Cut". Is your file that cut?`: `Your file doesn't name an edition; the only BEQ for its track is for the "Directors Cut". Is your file that edition?`,
		`Blank BEQ (no cut named) and your file is Extended: use it for this cut?`:                                   `This BEQ doesn't name an edition, and your file is the Extended edition: use it for this edition?`,
		`BEQs exist for your track, but none fit: a different cut (Redux)`:                                           `BEQs exist for your track, but none fit: a different edition (Redux)`,
		`Only BEQ for your track`:               `Only BEQ for your track`,
		`No BEQ for your track (DTS-HD MA 2.0)`: `No BEQ for this track (DTS-HD MA 2.0)`,
		`Won on author order`:                   `Author preference`,
		`Won on episode`:                        `Won on episode`,
		`BEQs exist for your track, but none fit: made for the "Final Cut" edition, which you have as a separate file (Final Cut)`:    `BEQs exist for your track, but none fit: made for the "Final Cut", which you have as a separate file`,
		`BEQs exist for your track, but none fit: made for the "Unrated Cut" edition, which you have as a separate file (Unrated)`:    `BEQs exist for your track, but none fit: made for the "Unrated Cut", which you have as a separate file ("Unrated")`,
		`This BEQ doesn't name an edition, and your file is the Extended Edition edition: use it for this edition?`:                   `This BEQ doesn't name an edition, and your file is the Extended Edition: use it for this edition?`,
		`Your file doesn't name an edition; the only BEQ for its track is for the "Extended Cut" edition. Is your file that edition?`: `Your file doesn't name an edition; the only BEQ for its track is for the "Extended Cut". Is your file that edition?`,
		`Your file doesn't name an edition; the only BEQ for its track is for the "Unrated" edition. Is your file that edition?`:      `Your file doesn't name an edition; the only BEQ for its track is for the "Unrated" edition. Is your file that edition?`,
	}
	for in, want := range cases {
		if got := newWording(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}
