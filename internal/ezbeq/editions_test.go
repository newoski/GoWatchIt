package ezbeq

import (
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Edition strings below are real values from the BEQ catalogue (Dec 2026).

func TestEditionParts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want [][]string
		wild bool
	}{
		// cuts
		{"Theatrical Cut", [][]string{{"theatrical"}}, false},
		{"Extended Cut", [][]string{{"extended"}}, false},
		{"Director's Cut", [][]string{{"directors"}}, false},
		{`Director"s Cut`, [][]string{{"directors"}}, false},
		{"UHD DIrectors Cut", [][]string{{"directors"}}, false},
		{"Theratrical Cut", [][]string{{"theatrical"}}, false},
		{"Uncut", [][]string{{"unrated"}}, false},
		{"Uncensored", [][]string{{"unrated"}}, false},
		{"Unrated Extended Cut", [][]string{{"extended", "unrated"}}, false},
		{"Extended Collector's Edition", [][]string{{"extended"}}, false},
		{"Final Cut", [][]string{{"final"}}, false},
		{"The Final Cut", [][]string{{"final"}}, false},
		{"Project 4K77", [][]string{{"4k77"}}, false},
		{"Criterion Collection Blu-ray", [][]string{{"criterion"}}, false},
		{"Hong Kong Cut, Hong Kong Blu-Ray", [][]string{{"hongkong"}, {"hongkong"}}, false},
		// several cuts in one entry
		{"DC+SE+TC", [][]string{{"directors"}, {"special"}, {"theatrical"}}, false},
		{"Extended / Theatrical", [][]string{{"extended"}, {"theatrical"}}, false},
		{"Unrated & Extended", [][]string{{"unrated"}, {"extended"}}, false},
		{"Theatrical/ Director's Cut", [][]string{{"theatrical"}, {"directors"}}, false},
		{"Special Edition / Theatrical Cut", [][]string{{"special"}, {"theatrical"}}, false},
		{"SE Extended Version", [][]string{{"extended", "special"}}, false},
		{"Theatrical Cut, UHD", [][]string{{"theatrical"}}, false},
		// not a cut: source, format, language, notes
		{"UHD", nil, false},
		{"Blu-ray", nil, false},
		{"2160p", nil, false},
		{"German Blu-Ray", nil, false},
		{"DVD LPCM 2.0", nil, false},
		{"Laserdisc Dolby Surround/DVD Audio", nil, false},
		{"Movies Anywhere Release", nil, false},
		{"3D-Disc 1", nil, false},
		{"US, UK Blu Ray", nil, false},
		{"English", nil, false},
		{"WARNING", nil, false},
		{"", nil, false},
		// all cuts
		{"Both cuts", nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, wild := editionParts(tc.in)
			assert.Equal(t, tc.wild, wild)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestEditionScore(t *testing.T) {
	t.Parallel()
	const reject, loose, generic = editionReject, editionLoose, editionGeneric
	tests := []struct {
		name        string
		beq         string
		file        models.Edition
		looseOn     bool
		want        int
		wantAtLeast bool // want is a lower bound (exact matches add a point per shared word)
	}{
		// Owen's reports
		{"Close Encounters SE gets DC+SE+TC", "DC+SE+TC", models.EditionSpecialEdition, false, editionExact, true},
		{"Close Encounters DC gets DC+SE+TC", "DC+SE+TC", models.EditionDirectorsCut, false, editionExact, true},
		{"Close Encounters plain gets DC+SE+TC (has TC)", "DC+SE+TC", models.EditionNone, false, editionExact, false},
		{"Star Wars 4K77", "Project 4K77", "4K77", false, editionExact, true},
		{"Empire 4K80 not 4K77", "Project 4K77", "4K80", false, reject, false},
		{"Apocalypse Now Final Cut", "Final Cut", "Final Cut", false, editionExact, true},
		{"Apocalypse Now Final Cut vs The Final Cut", "The Final Cut", "Final Cut", false, editionExact, true},
		// regular file
		{"plain file, theatrical BEQ", "Theatrical Cut", models.EditionNone, false, editionExact, false},
		{"plain file, generic BEQ", "UHD", models.EditionNone, false, generic, false},
		{"plain file, no edition BEQ", "", models.EditionNone, false, generic, false},
		{"plain file, other cut, loose off", "Unrated Cut", models.EditionNone, false, reject, false},
		{"plain file, other cut, loose on", "Unrated Cut", models.EditionNone, true, loose, false},
		{"file tagged Theatrical behaves like plain", "Extended Cut", "Theatrical Cut", true, loose, false},
		{"plain file, misread Laserdisc as SE before", "Laserdisc Dolby Surround/DVD Audio", models.EditionNone, false, generic, false},
		// file with an edition
		{"extended file, extended BEQ", "Extended Cut", models.EditionExtended, false, editionExact, true},
		{"extended file, generic BEQ", "UHD", models.EditionExtended, false, generic, false},
		{"extended file, theatrical BEQ is never used", "Theatrical Cut", models.EditionExtended, true, reject, false},
		{"unrated extended file prefers both words", "Unrated Extended Cut", "Unrated Extended", false, editionExact + 2, false},
		{"unrated extended file, extended only", "Extended Cut", "Unrated Extended", false, editionExact + 1, false},
		{"Extended Edition name with the word Edition", "Extended Edition", "Extended Edition", false, editionExact, true},
		{"both cuts", "Both cuts", models.EditionExtended, false, generic, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := editionScore(tc.beq, tc.file, tc.looseOn)
			if tc.wantAtLeast {
				assert.GreaterOrEqual(t, got, tc.want)
			} else {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestSearchPicksBestEdition(t *testing.T) {
	t.Parallel()
	// one title with several editions, in an unhelpful catalogue order (TestMain config: loose matching on)
	ed := func(id, author, edition string) models.BeqCatalog {
		e := entry(id, author, 0, "1000", "DTS-HD MA 5.1")
		e.Edition = edition
		return e
	}
	catalog := []models.BeqCatalog{
		ed("unrated", "aron7awol", "Unrated Cut"),
		ed("imax", "aron7awol", "IMAX"),
		ed("uhd", "aron7awol", "UHD"),
		ed("theatrical", "aron7awol", "Theatrical Cut"),
		ed("extended", "aron7awol", "Extended Cut"),
		ed("dcsetc", "mobe1969", "DC+SE+TC"),
		ed("pref-ext-only", "mikejl", "Extended Cut"),
	}
	tests := []struct {
		name      string
		edition   models.Edition
		preferred string
		want      string
	}{
		{"plain file gets theatrical, not the first loose match", models.EditionNone, "", "theatrical"},
		{"extended file gets extended cut over generic UHD", models.EditionExtended, "aron7awol", "extended"},
		{"special edition gets DC+SE+TC", models.EditionSpecialEdition, "", "dcsetc"},
		{"IMAX file gets IMAX", "IMAX", "", "imax"},
		{"unknown cut takes the generic entry", "Rogue Cut", "", "uhd"},
		// proper match beats a loose fallback, even from the preferred author
		{"preferred author only has another cut", models.EditionNone, "mikejl", "theatrical"},
		// among proper matches the author priority decides
		{"preferred author: its exact cut over its own generic entry", models.EditionExtended, "nobody, aron7awol", "extended"},
		{"preferred author exact", models.EditionExtended, "mikejl", "pref-ext-only"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeEzbeq(t, catalog)
			c := f.client(t)
			m := defaultRequest("1000", "DTS-HD MA 5.1")
			m.Edition = tc.edition
			m.PreferredAuthor = tc.preferred
			got, err := c.searchCatalog(m)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.ID)
		})
	}
}

func TestSearchPreferredGenericBeatsOtherAuthorsExact(t *testing.T) {
	t.Parallel()
	a := entry("pref-generic", "remixmark", 0, "2000", "Atmos")
	a.Edition = "UHD"
	b := entry("other-exact", "aron7awol", 0, "2000", "Atmos")
	b.Edition = "Extended Cut"
	f := newFakeEzbeq(t, []models.BeqCatalog{b, a})
	m := defaultRequest("2000", "Atmos")
	m.Edition = models.EditionExtended
	m.PreferredAuthor = "remixmark"
	got, err := f.client(t).searchCatalog(m)
	require.NoError(t, err)
	assert.Equal(t, "pref-generic", got.ID, "author priority decides among proper matches")
}
