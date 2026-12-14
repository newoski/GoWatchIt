package beqflow

import "testing"

func TestNotificationText(t *testing.T) {
	movie := Subject{Title: "Fight Club", Year: 1999, Kind: KindMovie}
	ep := Subject{Title: "VisionQuest S01E01 · No Strings", Kind: KindEpisode}
	epWithYear := Subject{Title: "11 22 63 S01E01 · The Rabbit Hole", Year: 2016, Kind: KindEpisode}
	cases := []struct{ got, want string }{
		{loadedMsg(notifyName(movie), "t1g8rsfan · DTS-HD MA 5.1"), "BEQ loaded: Fight Club (1999) · t1g8rsfan · DTS-HD MA 5.1"},
		{loadedMsg(notifyName(ep), "mikejl · DD+ Atmos"), "BEQ loaded: VisionQuest S01E01 · No Strings · mikejl · DD+ Atmos"},
		{notifyName(epWithYear), "11 22 63 S01E01 · The Rabbit Hole"},
		{heldMsg("Joe Dirt (2001)", "remixmark · DTS-HD MA 5.1 · Made by the author's AI tool"),
			"BEQ held for review: Joe Dirt (2001) · remixmark · DTS-HD MA 5.1 · Made by the author's AI tool. Approve it in GoWatchIt."},
		{heldMsg("Rudy (Director's Cut) (1993)", "kaelaria · Atmos · This BEQ doesn't name an edition, and your file is the Director's Cut: use it for this edition?"),
			"BEQ held for review: Rudy (Director's Cut) (1993) · kaelaria · Atmos · This BEQ doesn't name an edition, and your file is the Director's Cut: use it for this edition? Approve it in GoWatchIt."},
		{unloadedMsg("Home Alone 3 (1997)", "No BEQ for this title"), "BEQ unloaded: Home Alone 3 (1997) · No BEQ for this title"},
		{unloadedMsg(notifyName(ep), "Kodi paused"), "BEQ unloaded: VisionQuest S01E01 · No Strings · Kodi paused"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got  %q\nwant %q", c.got, c.want)
		}
	}
}
