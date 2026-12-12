package ezbeq

import (
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Double load / duplicate notification: GoWatchIt creates a new client for every event, so each step
// below uses f.client(t), which reads ezBEQ's live status like a real event would.

func catchMeCatalog() []models.BeqCatalog {
	return []models.BeqCatalog{
		entry("cmiyc", "remixmark", 8, catchMeTMDB, "DTS-HD MA 5.1"),
		entry("other", "mobe1969", -2, "999", "DTS-HD MA 5.1"),
	}
}

func load(t *testing.T, f *fakeEzbeq, m *models.BeqSearchRequest) bool {
	t.Helper()
	loaded, err := f.client(t).LoadBeqProfileResult(m)
	require.NoError(t, err)
	return loaded
}

func TestSecondPlayEventDoesNotReload(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, catchMeCatalog())

	assert.True(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")), "first play loads")
	// e.g. Plex sends media.play and media.resume, or the same webhook twice
	assert.False(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")), "second event must not reload")
	assert.False(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")))
	assert.Equal(t, 1, f.patchCount(), "exactly one load sent to ezBEQ")
	assert.Empty(t, f.Deletes(), "no unload in between")
}

func TestReloadAfterUnload(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, catchMeCatalog())

	require.True(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")))
	// pause/stop
	require.NoError(t, f.client(t).UnloadBeqProfile(&models.BeqSearchRequest{Devices: []string{"master"}, Slots: []int{1}}))
	// resume
	assert.True(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")))
	assert.Equal(t, 2, f.patchCount())
}

func TestReloadWhenSlotChangedOutsideGoWatchIt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		slot models.BeqSlots
	}{
		{"unloaded in ezBEQ UI", models.BeqSlots{ID: "1", Active: true, Last: "Empty",
			Gains: []models.BeqSlotValue{{ID: "1", Value: 0}, {ID: "2", Value: 0}}}},
		{"other author loaded by Home Assistant at the same gain", models.BeqSlots{ID: "1", Active: true, Last: "Test 640", Author: "aron7awol",
			Gains: []models.BeqSlotValue{{ID: "1", Value: 3}, {ID: "2", Value: 3}}}},
		{"gain changed by hand", models.BeqSlots{ID: "1", Active: true, Last: "Test 640", Author: "remixmark",
			Gains: []models.BeqSlotValue{{ID: "1", Value: 8}, {ID: "2", Value: 8}}}},
		{"other slot active", models.BeqSlots{ID: "1", Active: false, Last: "Test 640", Author: "remixmark",
			Gains: []models.BeqSlotValue{{ID: "1", Value: 3}, {ID: "2", Value: 3}}}},
		{"older ezBEQ without gains in status", models.BeqSlots{ID: "1", Active: true, Last: "Test 640", Author: "remixmark"}},
		{"load error", models.BeqSlots{ID: "1", Active: true, Last: "ERROR",
			Gains: []models.BeqSlotValue{{ID: "1", Value: 3}, {ID: "2", Value: 3}}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeEzbeq(t, catchMeCatalog())
			require.True(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")))
			f.SetSlot(tc.slot)
			assert.True(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")), "must load again")
			assert.Equal(t, 2, f.patchCount())
		})
	}
}

func TestReloadWhenProfileOrGainDiffers(t *testing.T) {
	t.Parallel()
	f := newFakeEzbeq(t, catchMeCatalog())

	require.True(t, load(t, f, defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")))

	// MV settings no longer change the gain (MV is never applied): same BEQ, same gain, no reload
	m := defaultRequest(catchMeTMDB, "DTS-HD MA 5.1")
	m.MVMode = models.MVModeOff
	assert.False(t, load(t, f, m))
	assert.Equal(t, []float64{0, 0}, f.lastGains(t, "master"))

	// another title
	assert.True(t, load(t, f, defaultRequest("999", "DTS-HD MA 5.1")))
	assert.Equal(t, "other", f.lastEntry(t, "master"))

	// other slot
	m = defaultRequest("999", "DTS-HD MA 5.1")
	m.Slots = []int{2}
	assert.True(t, load(t, f, m))
	assert.Equal(t, 3, f.patchCount(), "initial, other title, other slot")
}

func TestDeviceStatusGainFormats(t *testing.T) {
	t.Parallel()
	// ezBEQ 2.13 (objects) and older versions (plain numbers) must both parse
	for _, raw := range []string{
		`{"master":{"name":"master","slots":[{"id":"1","last":"Empty","active":true,"gains":[{"id":"1","value":-2.5},{"id":"2","value":-2.5}]}]}}`,
		`{"master":{"name":"master","slots":[{"id":"1","last":"Empty","active":true,"gains":[-2.5,-2.5]}]}}`,
	} {
		d, err := mapToBeqDevice([]byte(raw))
		require.NoError(t, err)
		require.Len(t, d["master"].Slots[0].Gains, 2)
		assert.Equal(t, -2.5, d["master"].Slots[0].Gains[1].Value)
	}
}
