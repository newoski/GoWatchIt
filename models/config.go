package models

import "strings"

type EZBEQConfig struct {
	ID                            int64  `json:"-" db:"id"`
	AdjustMasterVolumeWithProfile bool   `json:"adjustmastervolumewithprofile" db:"adjust_master_volume_with_profile"`
	DenonIP                       string `json:"denonip" db:"denon_ip"`
	DenonPort                     string `json:"denonport" db:"denon_port"`
	DryRun                        bool   `json:"dryrun" db:"dry_run"`
	Enabled                       bool   `json:"enabled" db:"enabled"`
	EnableTVBEQ                   bool   `json:"enabletvbeq" db:"enable_tv_beq"`
	NotifyOnLoad                  bool   `json:"notifyonload" db:"notify_on_load"`
	NotifyOnUnLoad                bool   `json:"notifyonunload" db:"notify_on_unload"`
	PreferredAuthor               string `json:"preferredauthor" db:"preferred_author" default:"'aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007'"`
	Slots                         []int  `json:"slots" db:"slots"` // Store as JSON string in DB
	StopPlexIfMismatch            bool   `json:"stopplexifmismatch" db:"stop_plex_if_mismatch"`
	Port                          string `json:"port" db:"port"`
	URL                           string `json:"url" db:"url"`
	Scheme                        string `json:"scheme" db:"scheme"`
	UseAVRCodecSearch             bool   `json:"useavrcodecsearch" db:"use_avr_codec_search"`
	AVRBrand                      string `json:"avrbrand" db:"avr_brand"`
	AVRURL                        string `json:"avrurl" db:"avr_url"`
	LooseEditionMatching          bool   `json:"looseeditionmatching" db:"loose_edition_matching"`
	SkipEditionMatching           bool   `json:"skipeditionmatching" db:"skip_edition_matching"`

	// BEQ author ranking. PreferredAuthor (above) is a comma separated priority list: earlier = preferred,
	// authors not listed are still used as a fallback. BlacklistAuthor is never loaded and wins over PreferredAuthor.
	BlacklistAuthor string `json:"blacklistauthor" db:"blacklist_author" default:"''"`

	// Master volume (MV) rules applied to the miniDSP input gain.
	// MVMode is one of MVModeOff, MVModeCutsOnly, MVModeCutsAndBoosts.
	// Empty means "not set yet" (config from before this option existed); it is then derived from
	// AdjustMasterVolumeWithProfile so existing configs keep their behaviour.
	MVMode              string  `json:"mvmode" db:"mv_mode" default:"''"`
	MVBoostScalePercent float64 `json:"mvboostscalepercent" db:"mv_boost_scale_percent" default:"50"`
	MVBoostCapDB        float64 `json:"mvboostcapdb" db:"mv_boost_cap_db" default:"3"`

	// BEQ selection (Dec 2026). The catalogue's MV is a whole-track volume change meant for the AVR, so it is
	// never applied to the miniDSP: the input gain is set to NormalInputGainDB on load and on unload.
	// (The MV fields above are kept only so older databases load; they have no effect.)
	NormalInputGainDB float64 `json:"normalinputgaindb" db:"normal_input_gain_db" default:"0"`
	// review queue
	HoldAICreated          bool `json:"holdaicreated" db:"hold_ai_created" default:"1"`
	AutoApproveThreadCuts  bool `json:"autoapprovethreadcuts" db:"auto_approve_thread_cuts" default:"1"`
	ApproveResolutionNotes bool `json:"approveresolutionnotes" db:"approve_resolution_notes" default:"0"`
	ApproveCodecNotes      bool `json:"approvecodecnotes" db:"approve_codec_notes" default:"0"`
	// a plain file whose only BEQs name a cut: offer that BEQ in the review queue (replaces loose edition matching)
	// (no longer used: such a file now gets no match; a Manual Override covers a file that really is that edition)
	OfferCutForPlain bool `json:"offercutforplain" db:"offer_cut_for_plain" default:"1"`
	// UHD trust line: for a 4K file, a BEQ marked UHD from this author or anyone above them in the author order
	// beats BEQs not marked UHD ("none": no one)
	UHDTrustThrough string `json:"uhdtrustthrough" db:"uhd_trust_through" default:"'kaelaria'"`
	// codec detection: Plex's technical fields (off = GoWatchIt's original display-name logic)
	ExactCodecDetection bool `json:"exactcodecdetection" db:"exact_codec_detection" default:"1"`
	// ask Kodi which audio track is playing (PlexKodiConnect), and follow track switches while playing
	KodiTrackLookup    bool `json:"koditracklookup" db:"kodi_track_lookup" default:"1"`
	KodiFollowSwitches bool `json:"kodifollowswitches" db:"kodi_follow_switches" default:"1"`
	// backstop for webhooks Plex doesn't send: Kodi playing again after a pause reloads, Kodi stopping unloads
	KodiBackstop bool `json:"kodibackstop" db:"kodi_backstop" default:"1"`
	// "Use Kodi Playback Signals": start the BEQ as soon as Kodi starts a film (about 7 s before Plex's play
	// webhook), and the Kodi backstop above (which stays on unless switched off in the database)
	KodiFastStart bool `json:"kodifaststart" db:"kodi_fast_start" default:"1"`
	// clips Kodi plays straight from these folders (folder names, separated by commas) load their film's BEQ; so do
	// files whose name starts with _BEQ_. The film is the "Title (Year)" in the file name.
	KodiClipFolders string `json:"kodiclipfolders" db:"kodi_clip_folders" default:"'_Samples'"`
	// web UI: show the Dashboard page
	ShowDashboard bool   `json:"showdashboard" db:"show_dashboard" default:"1"`
	KodiURL       string `json:"kodiurl" db:"kodi_url" default:"''"` // empty: the Plex player's address, port 8080
	KodiUser      string `json:"kodiuser" db:"kodi_user" default:"''"`
	KodiPassword  string `json:"kodipassword" db:"kodi_password" default:"''"`
	// Kodi timing (0 = built-in default): port when the address has none, seconds between checks, checks a
	// switch must hold for, seconds to wait for an answer
	KodiPort           string `json:"kodiport" db:"kodi_port" default:"''"`
	KodiPollSeconds    int    `json:"kodipollseconds" db:"kodi_poll_seconds" default:"0"`
	KodiConfirmPolls   int    `json:"kodiconfirmpolls" db:"kodi_confirm_polls" default:"0"`
	KodiTimeoutSeconds int    `json:"koditimeoutseconds" db:"kodi_timeout_seconds" default:"0"`

	// Where things are (blank = built-in default):
	// libraries the "Scan whole library" button checks (comma separated Plex library names; blank = all movie
	// libraries / all TV libraries; "none" skips that kind)
	ScanMovieLibraries string `json:"scanmovielibraries" db:"scan_movie_libraries" default:"''"`
	// AutoScanTime: "HH:MM" (24-hour, local time) to scan the library daily; "" or "off" = never
	AutoScanTime    string `json:"autoscantime" db:"auto_scan_time" default:"'04:00'"`
	ScanTVLibraries string `json:"scantvlibraries" db:"scan_tv_libraries" default:"''"`
	// Media folders: what the folders hold, "path = movies | tv | both", separated by ";" or new lines.
	// Folders not listed: Plex TV libraries hold episodes; anything else is decided per file (as "both").
	MediaFolders string `json:"mediafolders" db:"media_folders" default:"''"`
	// regular expressions, several separated by " || ": episode files kept in a movie library (named groups
	// show, season, episode) and post-credits clip titles (the film is what's left after removing the match)
	EpisodeFilePatterns string `json:"episodefilepatterns" db:"episode_file_patterns" default:"''"`
	ClipTitlePatterns   string `json:"cliptitlepatterns" db:"clip_title_patterns" default:"''"`
	// the language assumed for a track Plex has no language for
	UnknownLanguage string `json:"unknownlanguage" db:"unknown_language" default:"''"`
}

// MV modes for EZBEQConfig.MVMode
const (
	MVModeOff           = "off"
	MVModeCutsOnly      = "cuts"
	MVModeCutsAndBoosts = "cutsandboosts"
)

// Defaults for MV boost handling, used for new configs
const (
	DefaultMVBoostScalePercent = 50.0
	DefaultMVBoostCapDB        = 3.0
)

// EffectiveMVMode resolves MVMode, falling back to the legacy AdjustMasterVolumeWithProfile toggle when unset.
// Unknown values resolve to cuts only, which can never make the bass louder than the BEQ author intended.
func (c EZBEQConfig) EffectiveMVMode() string {
	switch strings.ToLower(strings.TrimSpace(c.MVMode)) {
	case MVModeOff:
		return MVModeOff
	case MVModeCutsOnly:
		return MVModeCutsOnly
	case MVModeCutsAndBoosts:
		return MVModeCutsAndBoosts
	case "":
		if c.AdjustMasterVolumeWithProfile {
			return MVModeCutsAndBoosts
		}
		return MVModeOff
	default:
		return MVModeCutsOnly
	}
}

type HomeAssistantConfig struct {
	ID                              int64  `json:"-" db:"id"`
	Enabled                         bool   `json:"enabled" db:"enabled"`
	RemoteEntityName                string `json:"remoteentityname" db:"remote_entity_name"`
	MediaPlayerEntityName           string `json:"mediaplayerentitynmae" db:"mediaplayer_entity_name"`
	Token                           string `json:"token" db:"token"`
	TriggerAspectRatioChangeOnEvent bool   `json:"triggeraspectratiochangeonevent" db:"trigger_aspect_ratio_change_on_event"`
	NotifyEndpointName              string `json:"notifyendpointname" db:"notify_endpoint_name"`
	NotifyDisplayTime               int    `json:"notifydisplaytime" db:"notify_display_time"`
	URL                             string `json:"url" db:"url"`
	Port                            string `json:"port" db:"port"`
	Scheme                          string `json:"scheme" db:"scheme"`
}

type JellyfinConfig struct {
	ID               int64  `json:"-" db:"id"`
	APIToken         string `json:"apitoken" db:"api_token"`
	DeviceUUIDFilter string `json:"deviceuuidfilter" db:"device_uuid_filter"`
	Enabled          bool   `json:"enabled" db:"enabled"`
	OwnerNameFilter  string `json:"ownernamefilter" db:"owner_name_filter"`
	UserID           string `json:"userID" db:"user_id"`
	URL              string `json:"url" db:"url"`
	Port             string `json:"port" db:"port"`
	Scheme           string `json:"scheme" db:"scheme"`
	SkipTMDB         bool   `json:"skiptmdb" db:"skip_tmdb"`
}

type MainConfig struct {
	ID         int64  `json:"-" db:"id"`
	ListenPort string `json:"listenport" db:"listen_port"`
}

type PlexConfig struct {
	ID                   int64  `json:"-" db:"id"`
	DeviceUUIDFilter     string `json:"deviceuuidfilter" db:"device_uuid_filter"`
	Enabled              bool   `json:"enabled" db:"enabled"`
	EnableTrailerSupport bool   `json:"enabletrailersupport" db:"enable_trailer_support"`
	OwnerNameFilter      string `json:"ownernamefilter" db:"owner_name_filter"`
	Token                string `json:"token" db:"token"`
	URL                  string `json:"url" db:"url"`
	Port                 string `json:"port" db:"port"`
	Scheme               string `json:"scheme" db:"scheme"`
}

type HDMISyncConfig struct {
	ID                      int64  `json:"-" db:"id"`
	Enabled                 bool   `json:"enabled" db:"enabled"`
	Source                  string `json:"source" db:"source"`
	Time                    string `json:"time" db:"time"`
	Envy                    string `json:"envy" db:"envy"`
	PlayerIP                string `json:"playerip" db:"player_ip"`
	PlayerMachineIdentifier string `json:"playermachineidentifier" db:"player_machine_identifier"`
	Scheme                  string `json:"scheme" db:"scheme"`
}
