package config

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/iloveicedgreentea/go-plex/internal/database"
	"github.com/iloveicedgreentea/go-plex/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The ezbeqconfig table exactly as upstream develop (pr-117 image) creates it, before the MV / blacklist columns existed.
const upstreamEZBEQTable = `CREATE TABLE ezbeqconfig (
	id INTEGER,
	adjust_master_volume_with_profile BOOLEAN,
	denon_ip TEXT,
	denon_port TEXT,
	dry_run BOOLEAN,
	enabled BOOLEAN,
	enable_tv_beq BOOLEAN,
	notify_on_load BOOLEAN,
	notify_on_unload BOOLEAN,
	preferred_author TEXT,
	slots TEXT,
	stop_plex_if_mismatch BOOLEAN,
	port TEXT,
	url TEXT,
	scheme TEXT,
	use_avr_codec_search BOOLEAN,
	avr_brand TEXT,
	avr_url TEXT,
	loose_edition_matching BOOLEAN,
	skip_edition_matching BOOLEAN,
	PRIMARY KEY (id)
);`

func openUpgradeDB(t *testing.T, adjustMV bool) *sql.DB {
	t.Helper()
	// a real file, like /data on Unraid
	d, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "gowatchit.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = d.Close() })

	_, err = d.Exec(upstreamEZBEQTable)
	require.NoError(t, err)
	_, err = d.Exec(`INSERT INTO ezbeqconfig (id, adjust_master_volume_with_profile, dry_run, enabled, enable_tv_beq, notify_on_load,
		notify_on_unload, preferred_author, slots, stop_plex_if_mismatch, port, url, scheme, use_avr_codec_search, avr_brand, avr_url,
		loose_edition_matching, skip_edition_matching, denon_ip, denon_port)
		VALUES (0, ?, 0, 1, 0, 0, 0, 'aron7awol, mobe1969', '[1]', 0, '8080', '192.168.50.235', 'http', 0, '', '', 1, 0, '', '')`, adjustMV)
	require.NoError(t, err)

	require.NoError(t, database.RunMigrations(d))
	return d
}

func TestUpgradeFromUpstreamSchemaKeepsSettings(t *testing.T) {
	for _, adjustMV := range []bool{true, false} {
		d := openUpgradeDB(t, adjustMV)
		c := &Config{db: d}

		var got models.EZBEQConfig
		require.NoError(t, c.LoadConfig(context.Background(), &got), "existing rows must still load after the new columns are added")

		// existing settings untouched
		assert.True(t, got.Enabled)
		assert.Equal(t, "192.168.50.235", got.URL)
		assert.Equal(t, "8080", got.Port)
		assert.Equal(t, "aron7awol, mobe1969", got.PreferredAuthor)
		assert.Equal(t, []int{1}, got.Slots)
		assert.Equal(t, adjustMV, got.AdjustMasterVolumeWithProfile)

		// new columns get their defaults
		assert.Equal(t, "", got.BlacklistAuthor)
		assert.Equal(t, "", got.MVMode)
		assert.Equal(t, models.DefaultMVBoostScalePercent, got.MVBoostScalePercent)
		assert.Equal(t, models.DefaultMVBoostCapDB, got.MVBoostCapDB)

		// mode follows the old checkbox until a mode is saved
		want := models.MVModeOff
		if adjustMV {
			want = models.MVModeCutsAndBoosts
		}
		assert.Equal(t, want, got.EffectiveMVMode())

		// running migrations again (every container start) changes nothing
		require.NoError(t, database.RunMigrations(d))
		var again models.EZBEQConfig
		require.NoError(t, c.LoadConfig(context.Background(), &again))
		assert.Equal(t, got, again)
	}
}

func TestUpgradedConfigSavesNewFields(t *testing.T) {
	d := openUpgradeDB(t, true)
	c := &Config{db: d}

	var cfg models.EZBEQConfig
	require.NoError(t, c.LoadConfig(context.Background(), &cfg))
	cfg.MVMode = models.MVModeCutsOnly
	cfg.MVBoostScalePercent = 25
	cfg.MVBoostCapDB = 1.5
	cfg.BlacklistAuthor = "remixmark"
	require.NoError(t, c.SaveConfig(&cfg))

	var got models.EZBEQConfig
	require.NoError(t, c.LoadConfig(context.Background(), &got))
	assert.Equal(t, models.MVModeCutsOnly, got.MVMode)
	assert.Equal(t, 25.0, got.MVBoostScalePercent)
	assert.Equal(t, 1.5, got.MVBoostCapDB)
	assert.Equal(t, "remixmark", got.BlacklistAuthor)
	assert.Equal(t, "aron7awol, mobe1969", got.PreferredAuthor)
}

func TestFreshInstallHasDefaults(t *testing.T) {
	d, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "fresh.db"))
	require.NoError(t, err)
	defer func() { _ = d.Close() }()
	require.NoError(t, database.RunMigrations(d))

	// a row created by inserting only the old fields gets the new defaults
	_, err = d.Exec(`INSERT INTO ezbeqconfig (id, enabled) VALUES (0, 1)`)
	require.NoError(t, err)
	var scale, capDB float64
	var mode, blacklist string
	require.NoError(t, d.QueryRow(`SELECT mv_boost_scale_percent, mv_boost_cap_db, mv_mode, blacklist_author FROM ezbeqconfig`).Scan(&scale, &capDB, &mode, &blacklist))
	assert.Equal(t, 50.0, scale)
	assert.Equal(t, 3.0, capDB)
	assert.Equal(t, "", mode)
	assert.Equal(t, "", blacklist)
}
