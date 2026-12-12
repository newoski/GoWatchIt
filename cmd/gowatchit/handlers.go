package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iloveicedgreentea/go-plex/internal/beqflow"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/events"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/internal/plex"
	"github.com/iloveicedgreentea/go-plex/models"
)

func processWebhook(ctx context.Context, eventChan chan models.Event, c *gin.Context) {
	log := logger.GetLoggerFromContext(ctx)
	event, err := events.RequestToEvent(ctx, c.Request)
	if err != nil {
		log.Error("Error processing webhook",
			slog.Any("error", err),
		)
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	// ignored webhooks are not queued; duplicates are dropped; a waiting event is only dropped when the queue is full
	if enqueueEvent(log, eventChan, event) == "queued" {
		beqflow.WebhookArrived(event.Action) // the Kodi backstop stands down at once (see beqflow)
		beqflow.NotePlayer(event.PlayerIP)   // fast start uses it when Kodi's address is blank
	}

	c.JSON(200, gin.H{"message": "Webhook decoded successfully"})
}

func processHealthcheckWebhookGin(c *gin.Context) {
	c.String(http.StatusOK, "ok")
}

func processMinidspHookGin(c *gin.Context) {
	// TODO: implement mute and unmute
	c.String(http.StatusNotImplemented, "not implemented")
}

func profileHandler(ctx context.Context, c *gin.Context) {
	log := logger.GetLoggerFromContext(ctx)
	beqClient, err := ezbeq.NewClient()
	if err != nil {
		log.Error("Error creating beq client in profileHandler",
			slog.Any("error", err),
		)
	}
	profile := beqClient.GetLoadedProfile()
	if profile != nil {
		c.JSON(200, profile)
	}
}

// GetConfig returns all configurations from the database
func GetConfig(c *gin.Context) {
	cfg := config.GetConfig()
	if cfg == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "config manager not initialized"})
		return
	}

	// Create a map to store all configs
	configMap := make(map[string]interface{})

	// Load each config type
	ezbeqConfig := &models.EZBEQConfig{}
	haConfig := &models.HomeAssistantConfig{}
	jellyfinConfig := &models.JellyfinConfig{}
	hdmiConfig := &models.HDMISyncConfig{}
	plexConfig := &models.PlexConfig{}
	mainConfig := &models.MainConfig{}

	configs := map[string]interface{}{
		"ezbeq":         ezbeqConfig,
		"homeassistant": haConfig,
		"jellyfin":      jellyfinConfig,
		"hdmisync":      hdmiConfig,
		"plex":          plexConfig,
		"main":          mainConfig,
	}

	// Load each config
	for name, conf := range configs {
		if err := cfg.LoadConfig(c.Request.Context(), conf); err != nil {
			logger.GetLogger().Error(fmt.Sprintf("Failed to load %s config: %v", name, err))
			continue
		}
		configMap[name] = conf
	}

	// show the MV mode that is actually in effect (configs saved before the option existed derive it from the legacy toggle)
	ezbeqConfig.MVMode = ezbeqConfig.EffectiveMVMode()

	c.JSON(http.StatusOK, configMap)
}

// SaveConfig saves configurations to the database
func SaveConfig(c *gin.Context) {
	cfg := config.GetConfig()
	if cfg == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "config manager not initialized"})
		return
	}

	// Parse incoming JSON
	var configMap map[string]json.RawMessage
	if err := c.ShouldBindJSON(&configMap); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}

	// Check every section first, then save: a refused section must not leave the others half saved
	toSave, code, err := checkConfigSections(configMap)
	if err != nil {
		c.JSON(code, gin.H{"error": err.Error()})
		return
	}
	for _, sec := range toSave {
		if err := cfg.SaveConfig(sec.cfg); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to save %s config: %v", sec.name, err)})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "Configurations saved successfully"})
}

// GetLogs returns application logs (implement based on your logging system)
func GetLogs(c *gin.Context) {
	entries, err := logger.GetLogEntries()
	if err != nil {
		logger.GetLogger().Error("Failed to retrieve logs",
			"error", err,
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, entries)
}

type configSection struct {
	name string
	cfg  interface{}
}

// checkConfigSections decodes and checks every section of a settings save; nothing is saved here
func checkConfigSections(configMap map[string]json.RawMessage) ([]configSection, int, error) {
	configTypes := map[string]func() interface{}{
		"ezbeq":         func() interface{} { return &models.EZBEQConfig{} },
		"homeassistant": func() interface{} { return &models.HomeAssistantConfig{} },
		"jellyfin":      func() interface{} { return &models.JellyfinConfig{} },
		"hdmisync":      func() interface{} { return &models.HDMISyncConfig{} },
		"plex":          func() interface{} { return &models.PlexConfig{} },
		"main":          func() interface{} { return &models.MainConfig{} },
	}
	out := []configSection{}
	for name, data := range configMap {
		mk, exists := configTypes[name]
		if !exists {
			logger.GetLogger().Error(fmt.Sprintf("Unknown config type: %s", name))
			continue
		}
		configStruct := mk()
		if err := json.Unmarshal(data, configStruct); err != nil {
			return nil, http.StatusBadRequest, fmt.Errorf("invalid %s config: %v", name, err)
		}
		// keep the legacy MV toggle in sync with the MV mode so a rollback to an image without MV modes behaves the same
		if ez, ok := configStruct.(*models.EZBEQConfig); ok {
			normalizeEZBEQConfig(ez)
			if err := validateEZBEQConfig(ez); err != nil {
				return nil, http.StatusBadRequest, err
			}
		}
		out = append(out, configSection{name, configStruct})
	}
	return out, 0, nil
}

// normalizeEZBEQConfig resolves the MV mode, keeps the legacy toggle in sync and clamps the boost settings
func normalizeEZBEQConfig(ez *models.EZBEQConfig) {
	ez.MVMode = ez.EffectiveMVMode()
	ez.AdjustMasterVolumeWithProfile = ez.MVMode != models.MVModeOff
	ez.MVBoostScalePercent = math.Max(0, math.Min(100, ez.MVBoostScalePercent))
	ez.MVBoostCapDB = math.Max(0, math.Min(12, ez.MVBoostCapDB))
	if math.IsNaN(ez.NormalInputGainDB) {
		ez.NormalInputGainDB = 0
	}
	ez.NormalInputGainDB = math.Max(-72, math.Min(12, ez.NormalInputGainDB))
	clamp := func(v, lo, hi int) int {
		if v <= 0 {
			return 0 // built-in default
		}
		return max(lo, min(hi, v))
	}
	ez.KodiPollSeconds = clamp(ez.KodiPollSeconds, 1, 60)
	ez.KodiConfirmPolls = clamp(ez.KodiConfirmPolls, 1, 10)
	ez.KodiTimeoutSeconds = clamp(ez.KodiTimeoutSeconds, 1, 30)
	ez.KodiPort = strings.TrimSpace(ez.KodiPort)
	ez.UnknownLanguage = strings.TrimSpace(ez.UnknownLanguage)
}

// validateEZBEQConfig refuses settings that would break BEQ selection (bad patterns, a bad port)
func validateEZBEQConfig(ez *models.EZBEQConfig) error {
	if _, err := plex.Patterns(ez.EpisodeFilePatterns, plex.DefaultEpisodeFilePatterns); err != nil {
		return fmt.Errorf("episode file patterns: %w", err)
	}
	if strings.TrimSpace(ez.EpisodeFilePatterns) != "" {
		pats, _ := plex.Patterns(ez.EpisodeFilePatterns, "")
		for _, p := range pats {
			for _, g := range []string{"show", "season", "episode"} {
				if p.SubexpIndex(g) < 0 {
					return fmt.Errorf("episode file pattern %q needs a (?P<%s>...) group", p.String(), g)
				}
			}
		}
	}
	if _, err := plex.ParseFolders(ez.MediaFolders); err != nil {
		return fmt.Errorf("media folders: %w", err)
	}
	if _, err := plex.Patterns(ez.ClipTitlePatterns, plex.DefaultClipTitlePatterns); err != nil {
		return fmt.Errorf("post-credits clip patterns: %w", err)
	}
	if ez.KodiPort != "" {
		if n, err := strconv.Atoi(ez.KodiPort); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("kodi port %q is not a port number", ez.KodiPort)
		}
	}
	return nil
}
