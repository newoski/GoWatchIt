package plex

import (
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetEditionPassesUnknownNamesThrough(t *testing.T) {
	t.Parallel()
	tests := []struct {
		title, file string
		want        models.Edition
	}{
		// names BEQ matching needs to see
		{"Final Cut", "Apocalypse Now (1979) {edition-Final Cut} Remux 2160p HDR TrueHD Atmos.mkv", "Final Cut"},
		{"4K77", "Star Wars (1977) {edition-4K77}.mkv", "4K77"},
		{"IMAX", "x.mkv", "IMAX"},
		// tag only in the file name
		{"", "Apocalypse Now (1979) {edition-Final Cut} Remux 2160p HDR TrueHD Atmos.mkv", "Final Cut"},
		{"", "Close Encounters (1977) {edition-Special Edition}.mkv", models.EditionSpecialEdition},
		// known editions keep their usual values
		{"Extended Edition", "x.mkv", models.EditionExtended},
		{"Director's Cut", "x.mkv", models.EditionDirectorsCut},
		{"Unrated Edition", "x.mkv", models.EditionUnrated},
		// nothing
		{"", "Close Encounters of the Third Kind (1977) Remux 2160p HDR DTS-HD MA", models.EditionNone},
	}
	for _, tc := range tests {
		var data models.MediaContainer
		data.Video.EditionTitle = tc.title
		data.Video.Media.Part.File = tc.file
		got, err := getEdition(&data)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got, "title %q file %q", tc.title, tc.file)
	}
}
