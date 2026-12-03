package main

import (
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
)

func TestNormalizeEZBEQConfig(t *testing.T) {
	tests := []struct {
		name       string
		in         models.EZBEQConfig
		wantMode   string
		wantLegacy bool
		wantScale  float64
		wantCap    float64
	}{
		{"off clears legacy toggle", models.EZBEQConfig{MVMode: "off", AdjustMasterVolumeWithProfile: true, MVBoostScalePercent: 50, MVBoostCapDB: 3}, models.MVModeOff, false, 50, 3},
		{"cuts sets legacy toggle", models.EZBEQConfig{MVMode: "cuts", MVBoostScalePercent: 50, MVBoostCapDB: 3}, models.MVModeCutsOnly, true, 50, 3},
		{"cuts+boosts sets legacy toggle", models.EZBEQConfig{MVMode: "cutsandboosts", MVBoostScalePercent: 50, MVBoostCapDB: 3}, models.MVModeCutsAndBoosts, true, 50, 3},
		{"empty mode keeps legacy on", models.EZBEQConfig{AdjustMasterVolumeWithProfile: true, MVBoostScalePercent: 50, MVBoostCapDB: 3}, models.MVModeCutsAndBoosts, true, 50, 3},
		{"empty mode keeps legacy off", models.EZBEQConfig{MVBoostScalePercent: 50, MVBoostCapDB: 3}, models.MVModeOff, false, 50, 3},
		{"clamps out of range values", models.EZBEQConfig{MVMode: "cutsandboosts", MVBoostScalePercent: 250, MVBoostCapDB: 40}, models.MVModeCutsAndBoosts, true, 100, 12},
		{"clamps negatives", models.EZBEQConfig{MVMode: "cutsandboosts", MVBoostScalePercent: -5, MVBoostCapDB: -3}, models.MVModeCutsAndBoosts, true, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.in
			normalizeEZBEQConfig(&c)
			assert.Equal(t, tc.wantMode, c.MVMode)
			assert.Equal(t, tc.wantLegacy, c.AdjustMasterVolumeWithProfile)
			assert.Equal(t, tc.wantScale, c.MVBoostScalePercent)
			assert.Equal(t, tc.wantCap, c.MVBoostCapDB)
		})
	}
}
