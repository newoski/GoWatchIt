package plex

import "testing"

func FuzzNames(f *testing.F) {
	for _, s := range []string{"Agatha.All.Along.101.X.mkv", "/tv/Loki/Season 01/S01E02.mkv", "a = tv; b = both", "\\\\x\\y", "1x02", "=", ";;"} {
		f.Add(s)
	}
	pats, _ := Patterns("", DefaultEpisodeFilePatterns)
	f.Fuzz(func(t *testing.T, s string) {
		EpisodeFromFileNameWith(s, pats)
		ParentOfClip(s)
		ShowFromFolder(s)
		if fs, err := ParseFolders(s); err == nil {
			MatchFolder(s, fs)
		}
		ExactCodec(AudioTrack{Codec: s, Profile: s, Layout: s})
		Languages(s)
	})
}
