package beqflow

import (
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
)

func TestNotificationText(t *testing.T) {
	movie := Subject{Title: "Fight Club", Year: 1999, Kind: KindMovie}
	ep := Subject{Title: "VisionQuest S01E01 · No Strings", Kind: KindEpisode}
	epWithYear := Subject{Title: "11 22 63 S01E01 · The Rabbit Hole", Year: 2016, Kind: KindEpisode}
	cases := []struct{ got, want string }{
		{loadedMsg(notifyName(movie), "t1g8rsfan · DTS-HD MA 5.1"), "BEQ loaded: Fight Club (1999) · t1g8rsfan · DTS-HD MA 5.1"},
		{loadedMsg(notifyName(ep), "mikejl · DD+ Atmos"), "BEQ loaded: VisionQuest S01E01 · No Strings · mikejl · DD+ Atmos"},
		{notifyName(epWithYear), "11 22 63 S01E01 · The Rabbit Hole"},
		{heldMsg, "BEQ Held for Review"},
		{unloadedMsg("Home Alone 3 (1997)", "No BEQ for this title"), "BEQ unloaded: Home Alone 3 (1997) · No BEQ for this title"},
		{unloadedMsg(notifyName(ep), "Kodi paused"), "BEQ unloaded: VisionQuest S01E01 · No Strings · Kodi paused"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got  %q\nwant %q", c.got, c.want)
		}
	}
}

// the Active page and "load on approval" follow play, pause and stop
func TestActivePlayState(t *testing.T) {
	playMu.Lock()
	saved := lastPlay
	lastPlay = &playState{subject: Subject{TitleKey: "plex:1", Title: "The Princess Bride", Year: 1987, Kind: KindMovie}}
	playMu.Unlock()
	defer func() { playMu.Lock(); lastPlay = saved; playMu.Unlock() }()

	if a := Active(); !a.Playing || a.Paused || a.TitleKey != "plex:1" {
		t.Fatalf("playing: %+v", a)
	}
	if ReloadIfPlaying("plex:2") {
		t.Fatal("reloaded a title that isn't playing")
	}
	WebhookArrived(models.ActionPause)
	if a := Active(); !a.Paused {
		t.Fatalf("pause not seen: %+v", a)
	}
	if ReloadIfPlaying("plex:1") {
		t.Fatal("reloaded while paused: it should load on resume")
	}
	WebhookArrived(models.ActionResume)
	if a := Active(); a.Paused {
		t.Fatalf("resume not seen: %+v", a)
	}
	WebhookArrived(models.ActionStop)
	if a := Active(); a.Playing {
		t.Fatalf("stop not seen: %+v", a)
	}
	if ReloadIfPlaying("plex:1") {
		t.Fatal("reloaded after stop")
	}
}
