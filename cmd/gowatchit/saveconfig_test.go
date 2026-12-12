package main

import (
	"encoding/json"
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/require"
)

// a refused section means nothing is handed on for saving, so no section is half saved
func TestCheckConfigSectionsAllOrNothing(t *testing.T) {
	bad := map[string]json.RawMessage{
		"plex":  json.RawMessage(`{"enabled":true,"url":"10.0.0.9"}`),
		"ezbeq": json.RawMessage(`{"enabled":true,"mediafolders":"/movies = skip"}`),
	}
	toSave, code, err := checkConfigSections(bad)
	require.Error(t, err)
	require.Equal(t, 400, code)
	require.Contains(t, err.Error(), "movies, tv or both")
	require.Empty(t, toSave)

	good := map[string]json.RawMessage{
		"plex":  json.RawMessage(`{"enabled":true,"url":"10.0.0.9"}`),
		"ezbeq": json.RawMessage(`{"enabled":true,"mediafolders":"/movies = movies","kodipollseconds":500}`),
		"other": json.RawMessage(`{}`),
	}
	toSave, _, err = checkConfigSections(good)
	require.NoError(t, err)
	require.Len(t, toSave, 2)
	for _, s := range toSave {
		if ez, ok := s.cfg.(*models.EZBEQConfig); ok {
			require.Equal(t, 60, ez.KodiPollSeconds, "clamped before saving")
		}
	}
}
