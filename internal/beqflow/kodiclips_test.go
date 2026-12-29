package beqflow

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/internal/kodi"
	"github.com/iloveicedgreentea/go-plex/models"
)

func TestParseClipName(t *testing.T) {
	cases := []struct {
		name, title string
		year        int
		edition     string
		ok          bool
	}{
		{"02 - Project Hail Mary (2026) - 1h49m54s - boom 31-40Hz heavy.mkv", "Project Hail Mary", 2026, "", true},
		{"_BEQ_ 02 - Project Hail Mary (2026) - 1h49m54s.mkv", "Project Hail Mary", 2026, "", true},
		{"_BEQ_Blade Runner 2049 (2017) 1h12m.mkv", "Blade Runner 2049", 2017, "", true},
		{"14 - Mission Impossible - Fallout (2018) - 1h05m.mkv", "Mission Impossible - Fallout", 2018, "", true},
		{"Batman v Superman (2016) {edition-Ultimate Edition} - 2h10m.mkv", "Batman v Superman", 2016, "Ultimate Edition", true},
		{"Batman v Superman Dawn of Justice (2016) (Ultimate Edition) - 2h10m.mkv", "Batman v Superman Dawn of Justice", 2016, "Ultimate Edition", true},
		{"07 - 40-50Hz - Midway (2019) - 0h10m31s.mkv", "Midway", 2019, "", true},
		{"01 - 15-20Hz - Dune Part Two (2024) - 0h35m.mkv", "Dune Part Two", 2024, "", true},
		{"11 - 60-70Hz - The Dark Knight (2008) - 1h0m.mkv", "The Dark Knight", 2008, "", true},
		{"03 - 31.5Hz - Tenet (2020) - 1h.mkv", "Tenet", 2020, "", true},
		{"PHM02_28-58s_v1.mkv", "", 0, "", false},
	}
	for _, c := range cases {
		title, year, ed, ok := parseClipName(c.name)
		if title != c.title || year != c.year || ed != c.edition || ok != c.ok {
			t.Errorf("%q: got %q %d %q %v", c.name, title, year, ed, ok)
		}
	}
}

func TestIsKodiClip(t *testing.T) {
	f := "_Samples"
	yes := []string{
		"smb://192.168.50.233/Movies/_IMPORT/_Samples/30.to.40hz/02 - Project Hail Mary (2026) - 1h49m54s - boom 31-40Hz heavy.mkv",
		"nfs://tower/mnt/user/Movies/_IMPORT/_samples/x (2001).mkv",
		"smb://tower/Movies/Elsewhere/_BEQ_ Dune (2021) 1h.mkv",
	}
	no := []string{
		"smb://192.168.50.233/Movies/Project Hail Mary (2026)/Project Hail Mary (2026) Remux 2160p.mkv",
		"plugin://plugin.video.plexkodiconnect/movies/?plex_id=123&mode=play",
		"smb://tower/Movies/_IMPORT/_Samples/readme.txt",
		"smb://tower/Movies/_Samples (2020)/movie.mkv", // a folder only named like it
	}
	for _, p := range yes {
		if !isKodiClip(p, f) {
			t.Errorf("should be a clip: %s", p)
		}
	}
	for _, p := range no {
		if isKodiClip(p, f) {
			t.Errorf("should not be a clip: %s", p)
		}
	}
	if isKodiClip(yes[0], "") {
		t.Error("blank folder setting: only _BEQ_ names count")
	}
	if !isKodiClip(yes[0], "Clips, _Samples") {
		t.Error("comma-separated folders")
	}
}

func TestPickFilm(t *testing.T) {
	items := []fileItem{
		{"1", KindMovie, "Project Hail Mary", 2026, "Project Hail Mary (2026) Remux 2160p.mkv"},
		{"2", KindMovie, "Mission: Impossible - Fallout", 2018, "Mission Impossible - Fallout (2018).mkv"},
		{"3", KindMovie, "Batman v Superman: Dawn of Justice", 2016, "BvS (2016) Remux.mkv"},
		{"4", KindMovie, "Batman v Superman: Dawn of Justice", 2016, "BvS (2016) {edition-Ultimate Edition} Remux.mkv"},
		{"5", KindClip, "Dune Post Credits Scene", 2021, "x.mkv"},
		{"6", KindMovie, "Dune", 2021, "Dune (2021).mkv"},
		{"7", KindEpisode, "Dune", 2021, "Dune S01E01.mkv"},
	}
	check := func(title string, year int, ed, want string) {
		t.Helper()
		it, ok := pickFilm(items, title, year, ed)
		if want == "" {
			if ok {
				t.Errorf("%s: want no film, got %s", title, it.RatingKey)
			}
			return
		}
		if !ok || it.RatingKey != want {
			t.Errorf("%s %d %q: got %v %q, want %s", title, year, ed, ok, it.RatingKey, want)
		}
	}
	check("Project Hail Mary", 2026, "", "1")
	check("Project Hail Mary", 2025, "", "1") // a year off
	check("Mission Impossible - Fallout", 2018, "", "2")
	check("Batman v Superman Dawn of Justice", 2016, "", "3")
	check("Batman v Superman Dawn of Justice", 2016, "Ultimate Edition", "4")
	check("Batman v Superman Dawn of Justice", 2016, "Director's Cut", "")
	check("Dune", 2021, "", "6") // movies only, not the clip or an episode
	check("Unknown Film", 2001, "", "")
	// Owen's real titles vs file names (from the Dec 27 library)
	real := []fileItem{
		{"10", KindMovie, "13 Hours", 2016, "13 Hours The Secret Soldiers of Benghazi (2016) Remux 2160p HDR TrueHD Atmos 7.1.mkv"},
		{"11", KindMovie, "F1: The Movie", 2025, "F1 (2025) Remux 2160p HDR TrueHD Atmos 7.1.mkv"},
		{"12", KindMovie, "Furiosa: A Mad Max Saga", 2024, "Furiosa A Mad Max Saga (2024) Remux 2160p HDR TrueHD Atmos 7.1.mkv"},
		{"13", KindMovie, "Batman v Superman: Dawn of Justice (Ultimate Edition)", 2016, "Batman v Superman Dawn of Justice (2016) {edition-Ultimate Edition} Remux 2160p HDR TrueHD Atmos 7.1.mkv"},
		{"14", KindMovie, "Godzilla", 2014, "Godzilla (2014) Remux.mkv"},
		{"15", KindMovie, "Godzilla x Kong: The New Empire", 2024, "Godzilla x Kong The New Empire (2024).mkv"},
		{"16", KindMovie, "Godzilla Minus One", 2023, "Godzilla Minus One (2023).mkv"},
	}
	for _, c := range []struct {
		name, want string
	}{
		{"01 - 13 Hours The Secret Soldiers of Benghazi (2016) - 1h59m.mkv", "10"},
		{"F1 (2025) - 0h40m.mkv", "11"},
		{"Furiosa (2024) - 1h30m.mkv", "12"},
		{"Batman v Superman Dawn of Justice (2016) (Ultimate Edition) - 2h10m.mkv", "13"},
		{"06 - 30-40Hz - Godzilla Minus One (2023) - 1h41m44s.mkv", "16"},
		{"Godzilla (2014) - 1h40m.mkv", "14"},
	} {
		title, year, ed, _ := parseClipName(c.name)
		it, ok := pickFilm(real, title, year, ed)
		if !ok || it.RatingKey != c.want {
			t.Errorf("%s: got %v %q, want %s", c.name, ok, it.RatingKey, c.want)
		}
	}
}

func TestClipCountsAsKodisFile(t *testing.T) {
	f := "smb://tower/Movies/_IMPORT/_Samples/02 - Project Hail Mary (2026) - 1h49m54s.mkv"
	ctx := withClipFile(context.Background(), f)
	if !clipPlaying(ctx, f) || clipPlaying(ctx, f+"x") || clipPlaying(context.Background(), f) {
		t.Error("clipPlaying")
	}
	if sameFile(f, "1", "/Tower/Movies/Project Hail Mary (2026)/Project Hail Mary (2026) Remux 2160p.mkv") {
		t.Error("a clip is a different file than the film for sameFile; clipPlaying is what lets Kodi's answer count")
	}
}

// Owen's bass test samples: Kodi plays a lossless cut from the _Samples folder (not in Plex). The poller turns it
// into a play of its film, the film's BEQ loads on the track Kodi reports, and Kodi stopping unloads it.
func TestKodiClipLoadsFilmBEQ(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "aron", Title: "Black Panther: Wakanda Forever", Year: 2022, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "505642", Digest: "a"},
	})
	k := newFakeKodi(t, 1, 2)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) {
		c.KodiFastStart, c.KodiBackstop, c.KodiClipFolders = true, true, "_Samples"
	})
	film := "/Tower/Movies/Black Panther Wakanda Forever (2022)/Black Panther Wakanda Forever (2022) Remux 2160p HDR TrueHD Atmos 7.1.mkv"
	px := newFakePlex(t, plexItem{key: "12339", title: "Black Panther: Wakanda Forever", tmdb: "505642", res: "4k",
		file: film, tracks: []string{stereo, atmos}})
	pc := fakePlexClient(t, px)
	defer StopWatching()
	st := beqstore.Get()
	record(st, MatchView{Subject: Subject{TitleKey: "plex:12339", RatingKey: "12339", Title: "Black Panther: Wakanda Forever", Year: 2022,
		Kind: KindMovie, FileName: baseName(film)}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()})
	files = fileIndex{}
	forgetFastStarts()
	playMu.Lock()
	lastPlay = nil
	playMu.Unlock()
	old := fastStartEvery
	fastStartEvery = 20 * time.Millisecond
	defer func() { fastStartEvery = old }()

	clip := "smb://192.168.50.233/Movies/_IMPORT/_Samples/40.to.50hz/07 - Black Panther Wakanda Forever (2022) - 1h12m03s - slam.mkv"
	var mu sync.Mutex
	var got []models.Event
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	k.file.Store(clip)
	go func() {
		RunFastStart(ctx, func(e models.Event) { mu.Lock(); got = append(got, e); mu.Unlock() })
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(got) != 1 || !got[0].KodiClip || got[0].KodiFile != clip || got[0].Metadata.Key != "/library/metadata/12339" {
		mu.Unlock()
		t.Fatalf("clip event: %+v", got)
	}
	ev := got[0]
	mu.Unlock()
	cancel()
	<-done
	done = make(chan struct{})
	close(done)

	bc := ez.client(t)
	ev.Metadata.TMDB = "505642"
	if err := Play(context.Background(), &ev, pc, bc, ha.client(), bc.NewRequest(context.Background(), false, 2022, models.MediaTypeMovie, models.EditionNone, "505642", "")); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("clip didn't load the film's BEQ: %s", last)
	}
	playMu.Lock()
	ps := lastPlay
	playMu.Unlock()
	if ps == nil || ps.subject.TrackFrom != "kodi" {
		t.Fatalf("Kodi's track for the clip should count: %+v", ps)
	}
	// Kodi's notifications act at once for a clip: pause unloads, resume reloads, stop unloads
	clipNote(kodi.NotePause)
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("after Kodi paused the clip: %s", last)
	}
	n := len(ha.messages())
	clipNote(kodi.NotePause) // a second pause note (or the watch's own) doesn't unload or notify again
	if len(ha.messages()) != n {
		t.Fatalf("second pause notified again: %v", ha.messages())
	}
	clipNote(kodi.NoteResume)
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("after Kodi resumed the clip: %s", last)
	}
	clipNote(kodi.NoteStop)
	if last, _, _, _ := ez.state(); last != "Empty" {
		t.Fatalf("after the clip stopped: %s", last)
	}
	playMu.Lock()
	gone := lastPlay == nil
	playMu.Unlock()
	if !gone {
		t.Fatal("the clip's play is still current after its stop")
	}
}

// a Plex title ignores Kodi's notifications here: Plex's webhooks (and the backstop behind them) handle it
func TestClipNotesLeavePlexTitlesAlone(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "aron", Title: "Black Panther: Wakanda Forever", Year: 2022, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "505642", Digest: "a"},
	})
	k := newFakeKodi(t, 1, 2)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiBackstop, c.KodiFastStart = true, true })
	px := newFakePlex(t, plexItem{key: "12339", title: "Black Panther: Wakanda Forever", tmdb: "505642", res: "4k",
		file: "/Tower/Movies/Black Panther Wakanda Forever (2022) Remux 2160p HDR AC3 2.0.mkv", tracks: []string{stereo, atmos}})
	pc := fakePlexClient(t, px)
	defer StopWatching()
	// straight after a clip of the same film (TestKodiClipLoadsFilmBEQ): the film itself still loads
	if startedFromKodi("12339") {
		t.Fatal("a clip marked its film as already started from Kodi")
	}
	if err := play(t, pc, ez, ha, "12339", "505642", 2022); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("play didn't load: %s", last)
	}
	clipNote(kodi.NoteStop)
	clipNote(kodi.NotePause)
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("a Plex title was unloaded by Kodi's note: %s", last)
	}
}

// an unknown leading tag: clipEvent drops it and finds the film
func TestClipEventDropsUnknownLeadingTag(t *testing.T) {
	st := beqstore.Get()
	record(st, MatchView{Subject: Subject{TitleKey: "plex:777", RatingKey: "777", Title: "Midway", Year: 2019, Kind: KindMovie,
		FileName: "Midway (2019) Remux 2160p HDR TrueHD Atmos 7.1.mkv"}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()})
	files = fileIndex{}
	for _, f := range []string{
		"smb://tower/Movies/_SUBS/_Samples/Band.Reference/07 - 40-50Hz - Midway (2019) - 0h10m31s.mkv",
		"smb://tower/Movies/_SUBS/x/Reference - Midway (2019) - 0h10m.mkv",
	} {
		ev, ok := clipEvent(st, f, "kodi")
		if !ok || ev.Metadata.Key != "/library/metadata/777" {
			t.Errorf("%s: %v %+v", f, ok, ev.Metadata)
		}
	}
}
