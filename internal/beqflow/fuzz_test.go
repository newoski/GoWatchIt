package beqflow

import (
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
)

func FuzzFlowParsing(f *testing.F) {
	for _, s := range []string{"plugin://x/?plex_id=1", "smb://a/b%zz.mkv", "/movies/a = both", "Iron Man Post Credits Scene", "(", "?#"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		sameFile(a, b, b)
		searchWord(a)
		sameTitle(a, b)
		Classify(a, b, models.EZBEQConfig{MediaFolders: b, EpisodeFilePatterns: a, ClipTitlePatterns: b})
	})
}
