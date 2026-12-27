package beqflow

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/beqstore"
	"github.com/iloveicedgreentea/go-plex/models"
)

// Kodi's file is matched to its Plex item: plex_id in an add-on path, or the file name from the library scan (Owen's
// Kodi uses direct NFS paths)
func TestFastStartEventMatching(t *testing.T) {
	st := beqstore.Get()
	if st == nil {
		t.Skip("no store")
	}
	v := MatchView{Subject: Subject{TitleKey: "plex:10792", RatingKey: "10792", Title: "American Sniper", Year: 2014, Kind: KindMovie,
		FileName: "American Sniper (2014) Remux 2160p HDR TrueHD Atmos 7.1.mkv"}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()}
	record(st, v)
	e := MatchView{Subject: Subject{TitleKey: "plex:23533", RatingKey: "23533", Title: "Game of Thrones S01E01 · Winter Is Coming", Kind: KindEpisode,
		FileName: "Game.of.Thrones.S01E01.Winter.Is.Coming.mkv"}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()}
	record(st, e)
	files = fileIndex{} // rebuild

	ev, ok := fastStartEvent(st, "nfs://Tower/mnt/user/Movies/American Sniper (2014)/American%20Sniper%20(2014)%20Remux%202160p%20HDR%20TrueHD%20Atmos%207.1.mkv", "192.168.50.234")
	if !ok || ev.Metadata.Key != "/library/metadata/10792" || ev.Metadata.Type != models.MediaTypeMovie || !ev.FastStart || ev.Action != models.ActionPlay || ev.PlayerIP != "192.168.50.234" {
		t.Fatalf("direct path: %v %+v", ok, ev)
	}
	ev, ok = fastStartEvent(st, "smb://TOWER/TV/Game of Thrones/Season 01/Game.of.Thrones.S01E01.Winter.Is.Coming.mkv", "h")
	if !ok || ev.Metadata.Key != "/library/metadata/23533" || ev.Metadata.Type != models.MediaTypeShow {
		t.Fatalf("episode: %v %+v", ok, ev)
	}
	c := MatchView{Subject: Subject{TitleKey: "plex:32188", RatingKey: "32188", Title: "Ant Man and the Wasp Post Credits Scene #1", Kind: KindClip,
		FileName: "Ant-Man and the Wasp Post-Credits Scene #1 (2018) Remux 2160p HDR Atmos TrueHD.mkv"}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()}
	record(st, c)
	files = fileIndex{}
	ev, ok = fastStartEvent(st, "nfs://Tower/mnt/user/Movies/Marvel Cinematic Universe Collection (The Infinity Saga)/Post-Credits Scenes/Ant-Man and the Wasp Post-Credits Scene #1 (2018)/Ant-Man and the Wasp Post-Credits Scene #1 (2018) Remux 2160p HDR Atmos TrueHD.mkv", "h")
	if !ok || ev.Metadata.Key != "/library/metadata/32188" {
		t.Fatalf("file name with #: %v %+v", ok, ev)
	}
	ev, ok = fastStartEvent(st, "plugin://plugin.video.plexkodiconnect/movies/?plex_id=555&plex_type=movie&mode=play", "h")
	if !ok || ev.Metadata.Key != "/library/metadata/555" {
		t.Fatalf("add-on path: %v %+v", ok, ev)
	}
	for _, f := range []string{"nfs://Tower/Prerolls/intro.mkv", "http://192.168.50.233:32400/video/stream", ""} {
		if _, ok := fastStartEvent(st, f, "h"); ok {
			t.Fatalf("unmatched file started: %q", f)
		}
	}
}

// the first Plex play webhook after a fast start is the same play (skipped); a pause ends that, and a failed fast
// start leaves the webhook to Plex
func TestFastStartWebhookDedupe(t *testing.T) {
	forgetFastStarts()
	markFastStart("10792")
	if !takeFastStart("10792") {
		t.Fatal("first webhook not recognised")
	}
	if takeFastStart("10792") {
		t.Fatal("second webhook (e.g. a resume sent as play) skipped")
	}
	markFastStart("10792")
	WebhookArrived(models.ActionPause)
	if takeFastStart("10792") {
		t.Fatal("play after a pause skipped")
	}
	markFastStart("1")
	forgetFastStart("1")
	if startedFromKodi("1") {
		t.Fatal("forgotten fast start still counted")
	}
}

// the poller: Kodi starts a matched file -> one play event; the same file isn't started twice; after a stop the
// next start is handled again; with the setting off nothing happens
func TestRunFastStart(t *testing.T) {
	ez := newFakeEz(t, nil)
	k := newFakeKodi(t, 0, 1)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiFastStart = true })
	st := beqstore.Get()
	record(st, MatchView{Subject: Subject{TitleKey: "plex:10598", RatingKey: "10598", Title: "13 Hours", Year: 2016, Kind: KindMovie,
		FileName: "13 Hours The Secret Soldiers of Benghazi (2016) Remux 2160p HDR TrueHD Atmos 7.1.mkv"}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()})
	files = fileIndex{}
	forgetFastStarts()
	playMu.Lock()
	lastPlay = nil
	playMu.Unlock()
	old := fastStartEvery
	fastStartEvery = 20 * time.Millisecond
	defer func() { fastStartEvery = old }()

	var mu sync.Mutex
	got := []models.Event{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defer func() { cancel(); <-done }() // the poller has stopped before the interval is restored
	k.idle.Store(true)
	go func() {
		RunFastStart(ctx, func(e models.Event) { mu.Lock(); got = append(got, e); mu.Unlock() })
		close(done)
	}()
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(got) }

	time.Sleep(80 * time.Millisecond)
	if count() != 0 {
		t.Fatalf("started while nothing plays: %d", count())
	}
	k.file.Store("nfs://Tower/mnt/user/Movies/13 Hours (2016)/13 Hours The Secret Soldiers of Benghazi (2016) Remux 2160p HDR TrueHD Atmos 7.1.mkv")
	k.idle.Store(false)
	time.Sleep(120 * time.Millisecond)
	if count() != 1 || got[0].Metadata.Key != "/library/metadata/10598" || !strings.Contains(got[0].PlayerIP, "127.0.0.1") {
		t.Fatalf("after Kodi started: %d %+v", count(), got)
	}
	time.Sleep(100 * time.Millisecond)
	if count() != 1 {
		t.Fatalf("same file started twice: %d", count())
	}
	// stop, then the same film again (2 minutes' hold on the first start is used up by Plex's webhook)
	k.idle.Store(true)
	time.Sleep(60 * time.Millisecond)
	takeFastStart("10598")
	k.idle.Store(false)
	time.Sleep(120 * time.Millisecond)
	if count() != 2 {
		t.Fatalf("replay not started: %d", count())
	}
	// setting off: nothing
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiFastStart = false })
	k.idle.Store(true)
	time.Sleep(60 * time.Millisecond)
	forgetFastStarts()
	k.idle.Store(false)
	time.Sleep(120 * time.Millisecond)
	if count() != 2 {
		t.Fatalf("started with the setting off: %d", count())
	}
}

func TestFastStartThenPlexWebhook(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{
		{ID: "aron", Title: "Black Panther: Wakanda Forever", Year: 2022, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "505642", Digest: "a"},
	})
	k := newFakeKodi(t, 1, 2)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiFastStart = true })
	px := newFakePlex(t, plexItem{key: "12339", title: "Black Panther: Wakanda Forever", tmdb: "505642", res: "4k",
		file: "/Tower/Movies/Black Panther Wakanda Forever (2022) Remux 2160p HDR AC3 2.0.mkv", tracks: []string{stereo, atmos}})
	pc := fakePlexClient(t, px)
	defer StopWatching()
	forgetFastStarts()
	bc := ez.client(t)
	run := func(ev *models.Event) error {
		ev.Metadata = models.Metadata{Key: "/library/metadata/12339", TMDB: "505642", Year: 2022, Type: models.MediaTypeMovie, Title: "Black Panther: Wakanda Forever"}
		return Play(context.Background(), ev, pc, bc, ha.client(), bc.NewRequest(context.Background(), false, 2022, models.MediaTypeMovie, models.EditionNone, "505642", ""))
	}
	markFastStart("12339") // as RunFastStart does before queueing
	if err := run(&models.Event{Action: models.ActionPlay, FastStart: true}); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "aron" || len(ha.messages()) != 1 {
		t.Fatalf("fast start: %s, notifications %v", last, ha.messages())
	}
	// Plex's play webhook ~7 s later: nothing more (no second load, no second notification)
	if err := run(&models.Event{Action: models.ActionPlay}); err != nil {
		t.Fatal(err)
	}
	if n := len(ha.messages()); n != 1 {
		t.Fatalf("Plex's webhook handled again: %d notifications", n)
	}
	// pause, then a resume: handled as usual
	WebhookArrived(models.ActionPause)
	_ = bc.UnloadBeqProfile(bc.NewRequest(context.Background(), false, 2022, models.MediaTypeMovie, models.EditionNone, "505642", ""))
	if err := run(&models.Event{Action: models.ActionResume}); err != nil {
		t.Fatal(err)
	}
	if last, _, _, _ := ez.state(); last != "aron" {
		t.Fatalf("after resume: %s", last)
	}
	// a fast start whose Plex lookup fails leaves Plex's webhook to do the work
	markFastStart("404")
	ev := &models.Event{Action: models.ActionPlay, FastStart: true}
	ev.Metadata = models.Metadata{Key: "/library/metadata/404"}
	_ = Play(context.Background(), ev, pc, bc, ha.client(), bc.NewRequest(context.Background(), false, 0, models.MediaTypeMovie, models.EditionNone, "", ""))
	if startedFromKodi("404") {
		t.Fatal("failed fast start still blocks Plex's webhook")
	}
}

// Kodi not answering (address set but nothing listening): the poller backs off instead of asking every second
func TestFastStartBacksOff(t *testing.T) {
	ez := newFakeEz(t, nil)
	ha := newFakeHA(t)
	k := newFakeKodi(t, 0, 1)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiFastStart = true })
	k.srv.Close() // Kodi gone
	oldE, oldI := fastStartEvery, fastStartIdle
	fastStartEvery, fastStartIdle = 10*time.Millisecond, time.Hour
	defer func() { fastStartEvery, fastStartIdle = oldE, oldI }()
	before := k.asked.Load()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { RunFastStart(ctx, func(models.Event) {}); close(done) }()
	time.Sleep(150 * time.Millisecond)
	cancel()
	<-done
	if n := k.asked.Load() - before; n > 1 {
		t.Fatalf("asked a silent Kodi %d times", n)
	}
}

// file paths are literal: "#" and "%" are part of the name; only URLs lose their query and escapes
func TestKodiFileNameKeepsHashAndPercent(t *testing.T) {
	cases := map[string]string{
		"nfs://Tower/mnt/user/Movies/Post-Credits Scenes/Ant-Man and the Wasp Post-Credits Scene #1 (2018)/Ant-Man and the Wasp Post-Credits Scene #1 (2018) Remux 2160p HDR Atmos TrueHD.mkv": "Ant-Man and the Wasp Post-Credits Scene #1 (2018) Remux 2160p HDR Atmos TrueHD.mkv",
		"smb://nas/Movies/100% Wolf (2020)/100% Wolf (2020).mkv":                                "100% Wolf (2020).mkv",
		"/storage/emulated/0/Movies/Se7en #2.mp4":                                               "Se7en #2.mp4",
		"http://192.168.50.233:32400/library/parts/1/file%20name.mkv?X-Plex-Token=abc#frag":     "file name.mkv",
		"plugin://plugin.video.plexkodiconnect/movies/Ant%20Man%20%231.mkv?plex_id=1&mode=play": "Ant Man #1.mkv",
		"nfs://Tower/mnt/user/Movies/Not A Video/readme.txt":                                    "",
	}
	for in, want := range cases {
		if got := kodiFileName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// Kodi announces a play on its notification port: the BEQ starts right away, not at the next once-a-second check
func TestKodiPlayNotificationWakesFastStart(t *testing.T) {
	ez := newFakeEz(t, nil)
	k := newFakeKodi(t, 0, 1)
	ha := newFakeHA(t)
	saveConfig(t, ez, ha, k.srv.URL, func(c *models.EZBEQConfig) { c.KodiFastStart = true })
	st := beqstore.Get()
	record(st, MatchView{Subject: Subject{TitleKey: "plex:10598", RatingKey: "10598", Title: "13 Hours", Year: 2016, Kind: KindMovie,
		FileName: "13 Hours The Secret Soldiers of Benghazi (2016) Remux 2160p HDR TrueHD Atmos 7.1.mkv"}, Status: beq.StatusLoads, CheckedAt: time.Now().Unix()})
	files = fileIndex{}
	forgetFastStarts()
	playMu.Lock()
	lastPlay = nil
	playMu.Unlock()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conns := make(chan net.Conn, 1)
	go func() {
		if c, err := ln.Accept(); err == nil {
			conns <- c
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	oldEvery, oldPort := fastStartEvery, kodiNotifyPort
	fastStartEvery, kodiNotifyPort = time.Hour, port // only the notification can start it
	defer func() { fastStartEvery, kodiNotifyPort = oldEvery, oldPort }()

	var mu sync.Mutex
	var got []models.Event
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func() {
		RunFastStart(ctx, func(e models.Event) { mu.Lock(); got = append(got, e); mu.Unlock() })
		close(done)
	}()
	var c net.Conn
	select {
	case c = <-conns:
	case <-time.After(2 * time.Second):
		t.Fatal("GoWatchIt didn't connect to Kodi's notification port")
	}
	defer c.Close()
	k.file.Store("nfs://Tower/mnt/user/Movies/13 Hours (2016)/13 Hours The Secret Soldiers of Benghazi (2016) Remux 2160p HDR TrueHD Atmos 7.1.mkv")
	k.idle.Store(false)
	sent := time.Now()
	_, _ = c.Write([]byte(`{"jsonrpc":"2.0","method":"Player.OnPlay","params":{"data":{"item":{"type":"movie"}},"sender":"xbmc"}}`))
	for time.Since(sent) < time.Second {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].Metadata.Key != "/library/metadata/10598" {
		t.Fatalf("notification didn't start the BEQ: %+v", got)
	}
	if d := time.Since(sent); d > 500*time.Millisecond {
		t.Fatalf("too slow after the notification: %v", d)
	}
}

// a resume, a replay or the next clip of the same film doesn't search the catalogue again; a refresh forgets
func TestPlaybackSearchCache(t *testing.T) {
	ez := newFakeEz(t, []beq.Entry{{ID: "a", Title: "Dune", Year: 2021, Author: "aron7awol", AudioTypes: []string{"Atmos"}, TMDB: "438631"}})
	bc := ez.client(t)
	s := Subject{Kind: KindMovie, TMDB: "438631", Title: "Dune", Year: 2021}
	for i := 0; i < 3; i++ {
		if e, err := Entries(bc, s); err != nil || len(e) != 1 {
			t.Fatalf("entries: %v %v", e, err)
		}
	}
	ez.mu.Lock()
	n := ez.searches
	ez.mu.Unlock()
	if n != 1 {
		t.Fatalf("catalogue searched %d times", n)
	}
	forgetSearches()
	_, _ = Entries(bc, s)
	ez.mu.Lock()
	n = ez.searches
	ez.mu.Unlock()
	if n != 2 {
		t.Fatalf("after forgetting: %d searches", n)
	}
}
