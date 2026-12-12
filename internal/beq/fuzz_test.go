package beq

import "testing"

func FuzzRules(f *testing.F) {
	for _, s := range []string{"Director's Cut + UHD", "DC+SE+TC", "02E01", "1E1, 3-5", "2 -- Episodes 1-3", "Both cuts", ">35Hz Disc 2", "S01E02", "", "E-", "1-999999999"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		_ = ParseLabel(a)
		_ = FileCut(a)
		parseSeason(a)
		parseEpisodes(a)
		categorize(a)
		episodeAllowed(a, 3)
		resolutionOnly(a)
		e := Entry{ID: "x", Edition: a, Note: b, Season: a, Episodes: b, AudioTypes: FlexList{"Atmos"}, Warnings: FlexList{b}}
		Select(File{Codec: "Atmos", Edition: b, Season: 1, Episode: 2}, []Entry{e, {ID: "y", Edition: b, AudioTypes: FlexList{"Atmos"}}}, Settings{OfferCutForPlain: true, HoldAI: true}, nil)
	})
}
