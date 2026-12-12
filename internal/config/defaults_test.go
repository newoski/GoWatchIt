package config

import (
	"context"
	"strings"
	"testing"

	"github.com/iloveicedgreentea/go-plex/internal/database"
	"github.com/iloveicedgreentea/go-plex/models"
)

// a fresh install (no saved settings) gets the declared defaults, not all-off
func TestFreshInstallDefaults(t *testing.T) {
	db, err := database.GetDB(t.TempDir() + "/fresh.sqlite3")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{db: db} // its own database, not the package's shared one
	var c models.EZBEQConfig
	if err := cfg.LoadConfig(context.Background(), &c); err != nil {
		t.Fatal(err)
	}
	if !c.HoldAICreated || !c.ExactCodecDetection || !c.OfferCutForPlain || !c.KodiTrackLookup || !c.AutoApproveThreadCuts {
		t.Fatalf("switches off on a fresh install: %+v", c)
	}
	if c.ApproveResolutionNotes || c.ApproveCodecNotes {
		t.Fatal("off-by-default switches came on")
	}
	if c.PreferredAuthor == "" || strings.HasPrefix(c.PreferredAuthor, "'") {
		t.Fatalf("author order %q", c.PreferredAuthor)
	}
	// once saved, the saved values win
	c.HoldAICreated = false
	if err := cfg.SaveConfig(&c); err != nil {
		t.Fatal(err)
	}
	var d models.EZBEQConfig
	_ = cfg.LoadConfig(context.Background(), &d)
	if d.HoldAICreated {
		t.Fatal("saved value lost")
	}
}
