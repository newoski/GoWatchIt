package ezbeq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
	"github.com/iloveicedgreentea/go-plex/internal/beq"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/models"
)

var log = logger.GetLogger()

type BeqClient struct {
	Scheme    string
	ServerURL string
	Port      string
	// CurrentMasterVolume is the ADJUSTED gain last sent to the miniDSP inputs (after the MV rules), used for resume
	CurrentMasterVolume float64
	// CurrentEntryID is the catalog entry last loaded, used for resume
	CurrentEntryID   string
	CurrentMediaType string
	MuteStatus       bool
	MasterVolume     float64
	HTTPClient       *retryablehttp.Client
	DeviceInfo       []models.BeqDevices
}

// return a new instance of a plex client
func NewClient() (*BeqClient, error) {
	if !config.IsBeqEnabled() {
		return &BeqClient{}, nil
	}

	port := config.GetEZBeqPort()
	parsedUrl, err := url.ParseRequestURI(fmt.Sprintf("%s://%s", config.GetEZBeqScheme(), config.GetEZBeqUrl()))
	if err != nil {
		return nil, fmt.Errorf("error parsing url: %v", err)
	}
	c := &BeqClient{
		ServerURL:  parsedUrl.Host,
		Scheme:     parsedUrl.Scheme,
		Port:       port,
		HTTPClient: retryablehttp.NewClient(),
	}

	// set timeout
	c.HTTPClient.HTTPClient.Timeout = time.Second * 10
	log := logger.GetLogger()
	c.HTTPClient.Logger = log

	// update client with latest metadata from minidsp
	err = c.GetStatus()
	if err != nil {
		return c, fmt.Errorf("error initializing beq client while getting status - %w", err)
	}

	if len(c.DeviceInfo) == 0 {
		return c, errors.New("no ezBEQ hardware devices found. Check your settings and devices")
	}

	return c, nil
}

func (c *BeqClient) IsProfileLoaded() bool {
	profiles := c.GetLoadedProfile()

	for _, v := range profiles {
		if v != "Empty" {
			return true
		}
	}

	return false
}

func (c *BeqClient) GetLoadedProfile() (out map[string]string) {
	out = make(map[string]string)
	if c == nil {
		return out
	}

	if config.IsBeqEnabled() {
		// map the current profile to each device for any active slots
		// assuming the slots would have the same profile because why wouldnt they
		// BEQ will return "Empty" if no profile is loaded
		for _, k := range c.DeviceInfo {
			for _, v := range k.Slots {
				if v.Active {
					out[k.Name] = v.Last
				}
			}
		}
	}

	return out
}

// NewRequest returns a new request for ezbeq
func (c *BeqClient) NewRequest(ctx context.Context, skipSearch bool, year int, mediaType models.MediaType, edition models.Edition, tmdb string, codec models.CodecName) *models.BeqSearchRequest {
	log := logger.GetLoggerFromContext(ctx)
	deviceNames := make([]string, 0, len(c.DeviceInfo))

	for _, k := range c.DeviceInfo {
		deviceNames = append(deviceNames, k.Name)
	}
	if len(deviceNames) == 0 {
		log.Error("no devices found in DeviceInfo")
		return nil
	}

	// TODO: test and assert device names len

	mvMode, mvScale, mvCap := config.GetEZBeqMVPolicy()

	return &models.BeqSearchRequest{
		MVMode:              mvMode,
		MVBoostScalePercent: mvScale,
		MVBoostCapDB:        mvCap,
		DryrunMode:          config.IsBeqDryRun(),
		Slots:               config.GetEZBeqSlots(),
		PreferredAuthor:     config.GetEZBeqPreferredAuthor(),
		BlacklistAuthor:     config.GetEZBeqBlacklistAuthor(),
		Devices:             deviceNames,
		SkipSearch:          skipSearch,
		Year:                year,
		MediaType:           mediaType,
		TMDB:                tmdb,
		Codec:               codec,
		Edition:             edition,
	}
}

// GetStatus will get metadata from ezbeq and load into client
func (c *BeqClient) GetStatus() error {
	if c == nil {
		return errors.New("beq client is nil")
	}
	// get all devices
	res, err := c.makeReq("/api/2/devices", nil, http.MethodGet)
	if err != nil {
		return err
	}
	payload, err := mapToBeqDevice(res)
	if err != nil {
		return err
	}

	// add devices to client, it returns as a map not list
	for _, v := range payload {
		log.Debug("BEQ device",
			slog.String("name", v.Name),
		)
		c.DeviceInfo = append(c.DeviceInfo, v)
	}

	if len(c.DeviceInfo) == 0 || c.DeviceInfo == nil {
		return errors.New("no devices found")
	}

	return nil
}

func mapToBeqDevice(jsonData []byte) (beqPayload map[string]models.BeqDevices, err error) {
	err = json.Unmarshal(jsonData, &beqPayload)

	return beqPayload, err
}

// MuteCommand sends a mute on/off true = muted, false = not muted
func (c *BeqClient) MuteCommand(status bool) error {
	if c == nil {
		return errors.New("beq client is nil")
	}
	log.Debug("Running mute command")
	for _, v := range c.DeviceInfo {
		endpoint := fmt.Sprintf("/api/1/devices/%s/mute", v.Name)
		log.Debug("Muting device",
			slog.String("endpoint", endpoint),
		)
		var method string
		switch status {
		case true:
			method = http.MethodPut
		case false:
			method = http.MethodDelete
		}
		log.Debug("Running request",
			slog.String("method", method),
		)
		resp, err := c.makeReq(endpoint, nil, method)
		if err != nil {
			return err
		}

		// ensure we changed the status
		var out models.BeqDevices
		err = json.Unmarshal(resp, &out)
		if err != nil {
			return err
		}
		log.Info("Device mute status set",
			slog.String("device", v.Name),
			slog.Bool("mute_status", out.Mute),
		)

		if out.Mute != status {
			return fmt.Errorf("mute value %v requested but mute status is now %v", status, out.Mute)
		}

	}

	return nil
}

// MakeCommand sends the command of payload
func (c *BeqClient) MakeCommand(payload []byte) error {
	if c == nil {
		return errors.New("beq client is nil")
	}
	for _, v := range c.DeviceInfo {
		endpoint := fmt.Sprintf("/api/1/devices/%s", v.Name)
		_, err := c.makeReq(endpoint, payload, http.MethodPatch)
		if err != nil {
			return err
		}
	}

	return nil
}

// generic func for beq requests. Payload should be nil
func (c *BeqClient) makeReq(endpoint string, payload []byte, methodType string) ([]byte, error) {
	log := logger.GetLogger()
	log.Debug("Making request",
		slog.String("endpoint", endpoint),
		slog.String("method", methodType),
	)
	if c == nil {
		return nil, errors.New("beq client is nil")
	}
	var setHeader bool
	var req *retryablehttp.Request
	var err error

	switch methodType {
	case http.MethodPut:
		setHeader = true
	case http.MethodPatch:
		setHeader = true
	}
	// caller encodes stuff by using url.Values
	fullURL := fmt.Sprintf("%s://%s:%s%s", c.Scheme, c.ServerURL, c.Port, endpoint)

	// stupid - https://github.com/golang/go/issues/32897 can't pass a typed nil without panic, because its not an untyped nil
	// extra check in case you pass in []byte{}
	if len(payload) == 0 {
		req, err = retryablehttp.NewRequest(methodType, fullURL, nil)
	} else {
		req, err = retryablehttp.NewRequest(methodType, fullURL, bytes.NewBuffer(payload))
	}
	if err != nil {
		return []byte{}, err
	}

	if setHeader {
		req.Header.Set("Content-Type", "application/json")
	}

	// retry
	res, err := c.makeCallWithRetry(req)

	return res, err
}

// makeCallWithRetry returns response body and err
func (c *BeqClient) makeCallWithRetry(req *retryablehttp.Request) ([]byte, error) {
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			logger.GetLogger().Warn("error closing response body: %v")
		}
	}()

	resp, err := io.ReadAll(res.Body)
	if err != nil {
		log.Debug("Reading body failed",
			slog.String("error", err.Error()),
		)
		return nil, err
	}
	log.Debug("Response from BEQ",
		slog.String("response", string(resp)),
		slog.String("endpoint", req.URL.String()),
	)

	return resp, err
}

// authorCompare returns true if there is an author
func hasAuthor(s string) bool {
	hasAuthor := strings.ToLower(strings.TrimSpace(s))
	return hasAuthor != "none" && hasAuthor != ""
}

// parseAuthorList splits a comma separated author list into lower case names, dropping blanks and "none"
func parseAuthorList(s string) []string {
	out := []string{}
	for _, a := range strings.Split(s, ",") {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || a == "none" {
			continue
		}
		out = append(out, a)
	}
	return out
}

// rankByAuthor removes blacklisted authors and orders the rest by their position in the preferred list.
// Authors not in the preferred list are kept as a fallback after all preferred ones, in the order ezBEQ returned them.
// The blacklist always wins, even if an author is also in the preferred list.
func rankByAuthor(entries []models.BeqCatalog, preferred, blacklist string) []models.BeqCatalog {
	pref := parseAuthorList(preferred)
	block := parseAuthorList(blacklist)

	rank := func(author string) int { return authorRank(author, pref) }

	out := make([]models.BeqCatalog, 0, len(entries))
	for _, e := range entries {
		if slices.Contains(block, strings.ToLower(strings.TrimSpace(e.Author))) {
			log.Debug("Skipping blacklisted BEQ author",
				slog.String("title", e.Title),
				slog.String("author", e.Author),
			)
			continue
		}
		out = append(out, e)
	}
	// stable: ties keep ezBEQ's order
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i].Author) < rank(out[j].Author) })

	return out
}

// mvGainStep is the input gain resolution used for scaled boosts (miniDSP input gain works in 0.5 dB steps)
const mvGainStep = 0.5

// ezBEQ rejects input gains outside this range
const (
	minInputGainDB = -72.0
	maxInputGainDB = 12.0
)

// AdjustMV applies the MV rules to a catalog MV adjustment and returns the gain for the miniDSP inputs.
// Cuts (negative values) always apply in full, unless mode is off.
// Boosts (positive values) apply only in cuts-and-boosts mode: first scaled by boostScalePercent,
// then capped at boostCapDB, then rounded DOWN to the 0.5 dB grid so rounding never adds bass.
func AdjustMV(raw float64, mode string, boostScalePercent, boostCapDB float64) float64 {
	var gain float64
	switch {
	case mode == models.MVModeOff:
		gain = 0
	case raw <= 0:
		gain = raw
	case mode == models.MVModeCutsAndBoosts:
		scale := math.Max(0, math.Min(100, boostScalePercent)) / 100
		gain = math.Min(raw*scale, math.Max(0, boostCapDB))
		gain = math.Floor(gain/mvGainStep+1e-9) * mvGainStep
	default: // cuts only, or anything unknown
		gain = 0
	}

	// a broken setting must never produce a gain ezBEQ can't take
	if math.IsNaN(gain) || math.IsInf(gain, 0) {
		gain = 0
	}
	gain = math.Max(minInputGainDB, math.Min(maxInputGainDB, gain))
	// avoid sending -0
	if gain == 0 {
		return 0
	}
	return gain
}

// appliedProfile remembers what GoWatchIt last sent to the miniDSP. The BeqClient is recreated for every event,
// so this lives at package level. It's only trusted together with ezBEQ's live device status.
type appliedProfile struct {
	entryID string
	gain    float64
	devices string
	slots   string
}

// keyed by ezBEQ server address
var (
	appliedMu sync.Mutex
	applied   = map[string]*appliedProfile{}
)

func (c *BeqClient) serverKey() string {
	return fmt.Sprintf("%s://%s:%s", c.Scheme, c.ServerURL, c.Port)
}

func appliedKey(devices []string, slots []int) (string, string) {
	return strings.Join(devices, ","), fmt.Sprint(slots)
}

func (c *BeqClient) setApplied(p *appliedProfile) {
	appliedMu.Lock()
	defer appliedMu.Unlock()
	if p == nil {
		delete(applied, c.serverKey())
		return
	}
	applied[c.serverKey()] = p
}

// alreadyLoaded reports whether exactly this entry at this gain is live right now: GoWatchIt loaded it last,
// and ezBEQ's current status shows every target slot active, loaded (not Empty/ERROR), from the same author
// and with the same input gains. Anything else (someone unloaded or loaded something else in ezBEQ or Home
// Assistant, a gain was changed, an older ezBEQ without gains in its status) means it gets loaded again.
func (c *BeqClient) alreadyLoaded(entryID, author string, gain float64, devices []string, slots []int) bool {
	appliedMu.Lock()
	a := applied[c.serverKey()]
	appliedMu.Unlock()
	devKey, slotKey := appliedKey(devices, slots)
	if a == nil || a.entryID != entryID || a.gain != gain || a.devices != devKey || a.slots != slotKey {
		return false
	}
	for _, name := range devices {
		var dev *models.BeqDevices
		for i := range c.DeviceInfo {
			if c.DeviceInfo[i].Name == name {
				dev = &c.DeviceInfo[i]
			}
		}
		if dev == nil {
			return false
		}
		for _, slotID := range slots {
			var slot *models.BeqSlots
			for i := range dev.Slots {
				if dev.Slots[i].ID == strconv.Itoa(slotID) {
					slot = &dev.Slots[i]
				}
			}
			if slot == nil || !slot.Active || slot.Last == "" || slot.Last == "Empty" || slot.Last == "ERROR" {
				return false
			}
			if author != "" && !strings.EqualFold(slot.Author, author) {
				return false
			}
			if len(slot.Gains) == 0 {
				return false
			}
			for _, g := range slot.Gains {
				if math.Abs(g.Value-gain) > 0.01 {
					return false
				}
			}
		}
	}
	return true
}

// slotsOrDefault returns the configured slots, or slot 1 if none are configured
func slotsOrDefault(slots []int) []int {
	if len(slots) == 0 {
		return []int{1}
	}
	return slots
}

// searchCatalog will use ezbeq to search the catalog and then find the right match. tmdb data comes from plex, matched to ezbeq catalog
func (c *BeqClient) searchCatalog(m *models.BeqSearchRequest) (models.BeqCatalog, error) {
	// build query
	log := logger.GetLogger()
	log.Debug("Searching ezbeq catalog",
		slog.String("title", m.Title),
		slog.String("codec", string(m.Codec)),
		slog.Int("year", m.Year),
		slog.String("tmdb", m.TMDB),
	)
	q := url.Values{}
	q.Add("audiotypes", string(m.Codec))
	// dont add blank year
	if m.Year != 0 {
		q.Add("years", strconv.Itoa(m.Year))
	}
	// add tmdb id
	q.Add("tmdbid", m.TMDB)

	// search all authors: the preferred list is a priority order, not a whitelist. Ranking happens below.

	endpoint := fmt.Sprintf("/api/1/search?%s", q.Encode())

	var payload []models.BeqCatalog
	res, err := c.makeReq(endpoint, nil, http.MethodGet)
	if err != nil {
		return models.BeqCatalog{}, err
	}

	err = json.Unmarshal(res, &payload)
	if err != nil {
		return models.BeqCatalog{}, fmt.Errorf("error: %v // response: %v", err, string(res))
	}

	// drop blacklisted authors and put preferred authors first
	payload = rankByAuthor(payload, m.PreferredAuthor, m.BlacklistAuthor)
	pref := parseAuthorList(m.PreferredAuthor)
	skipEditions := config.IsBeqSkipEditionMatching()
	loose := config.IsBeqLooseEditionMatching()

	// Pick the best candidate: a proper edition match beats a loose fallback, then author priority,
	// then how well the edition fits. Ties keep the catalogue order.
	best := -1
	var bestKey [3]int
	for i := range payload {
		val := payload[i]
		// if skipping TMDB, set the IDs to match
		if config.IsJellyfinSkipTMDB() {
			if m.Title == "" {
				return models.BeqCatalog{}, errors.New("title is blank, can't skip TMDB")
			}
			log.Debug("Skipping TMDB for search")
			val.MovieDbID = m.TMDB
			payload[i].MovieDbID = m.TMDB
			if !strings.EqualFold(val.Title, m.Title) {
				log.Debug("Title mismatch",
					slog.String("catalog_title", val.Title),
					slog.String("search_title", m.Title),
				)
				continue
			}
		}
		log.Debug("Beq results",
			slog.String("title", val.Title),
			slog.Any("codec", val.AudioTypes),
			slog.String("id", val.ID),
			slog.String("author", val.Author),
		)
		// some BEQ entries have multiple audio types in one entry
		var audioMatch bool
		for _, v := range val.AudioTypes {
			if strings.EqualFold(v, string(m.Codec)) {
				audioMatch = true
				break
			}
		}
		if val.MovieDbID != m.TMDB || !audioMatch {
			continue
		}

		score := editionGeneric
		if !skipEditions {
			score = editionScore(val.Edition, m.Edition, loose)
		}
		log.Debug("Potential match found",
			slog.String("title", val.Title),
			slog.String("author", val.Author),
			slog.String("found_edition", val.Edition),
			slog.String("requested_edition", string(m.Edition)),
			slog.Int("edition_score", score),
		)
		if score < 0 {
			log.Warn("Found a potential match but editions did not match. Not loading",
				slog.String("title", val.Title),
				slog.String("author", val.Author),
				slog.String("found_edition", val.Edition),
				slog.String("requested_edition", string(m.Edition)),
			)
			continue
		}
		proper := 0
		if score > editionLoose {
			proper = 1
		}
		key := [3]int{proper, -authorRank(val.Author, pref), score}
		if best == -1 || keyGreater(key, bestKey) {
			best, bestKey = i, key
		}
	}

	if best == -1 {
		return models.BeqCatalog{}, errors.New("beq profile was not found in catalog")
	}
	match := payload[best]
	log.Info("Found a match in catalog",
		slog.String("author", match.Author),
		slog.String("found_edition", match.Edition),
		slog.String("requested_edition", string(m.Edition)),
		slog.Bool("loose_edition_fallback", bestKey[0] == 0),
	)
	return match, nil
}

func keyGreater(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// authorRank is the position of the author in the preferred list, or the list length for anyone else
func authorRank(author string, pref []string) int {
	author = strings.ToLower(strings.TrimSpace(author))
	for i, p := range pref {
		if p == author {
			return i
		}
	}
	return len(pref)
}

// checkEdition reports whether a catalogue entry may be loaded for the file's edition (see editionScore)
func checkEdition(val *models.BeqCatalog, edition models.Edition) bool {
	if config.IsBeqSkipEditionMatching() {
		return true
	}
	return editionScore(val.Edition, edition, config.IsBeqLooseEditionMatching()) >= 0
}

// LoadBeqProfile will load a profile into slot 1. If skipSearch true, rest of the params will be used (good for quick reload)
func (c *BeqClient) LoadBeqProfile(m *models.BeqSearchRequest) error {
	_, err := c.LoadBeqProfileResult(m)
	return err
}

// LoadBeqProfileResult loads a profile like LoadBeqProfile and reports whether anything was sent to ezBEQ.
// loaded is false when exactly this profile at this gain is already live (e.g. Plex sent play and resume,
// or the same webhook twice), so callers can skip a duplicate "loaded" notification.
func (c *BeqClient) LoadBeqProfileResult(m *models.BeqSearchRequest) (loaded bool, err error) {
	if !config.IsBeqEnabled() {
		log.Debug("BEQ is disabled, skipping")
		return false, nil
	}

	log.Debug("BEQ search request",
		slog.Any("request", m),
	)

	// if no devices provided, error
	if len(m.Devices) == 0 {
		return false, fmt.Errorf("no ezbeq devices provided. Can't load")
	}

	var catalog models.BeqCatalog
	// TODO: cache these in DB for faster lookup. Purge cache on new BEQ entry
	// if provided stuff is blank, we cant skip search
	// an adjusted gain of 0 is valid (MV off, or a boost in cuts only mode), so only the entry ID decides
	if m.EntryID == "" {
		m.SkipSearch = false
	}

	// gain sent to the miniDSP inputs
	var gain float64

	// skip searching when resuming for speed
	if !m.SkipSearch {
		// if AtmosMaybe, check if its really truehd 7.1. If fails, its atmos
		switch m.Codec {
		case "AtmosMaybe":
			m.Codec = "TrueHD 7.1"
			catalog, err = c.searchCatalog(m)
			if err != nil {
				m.Codec = "Atmos"
				catalog, err = c.searchCatalog(m)
				if err != nil {
					return false, err
				}
			}
			// most metadata contains DD+5.1 or something but its actually DD+ Atmos, so try a few options
		case "DD+Atmos5.1Maybe":
			m.Codec = "DD+ Atmos"
			catalog, err = c.searchCatalog(m)
			// else try DD+ 5.1
			if err != nil {
				m.Codec = "DD+ 5.1"
				catalog, err = c.searchCatalog(m)
				if err != nil {
					m.Codec = "DD+"
					catalog, err = c.searchCatalog(m)
					if err != nil {
						return false, err
					}
				}
			}
		case "DD+Atmos7.1Maybe":
			m.Codec = "DD+ Atmos"
			catalog, err = c.searchCatalog(m)
			// else try DD+ 7.1
			if err != nil {
				m.Codec = "DD+ 7.1"
				catalog, err = c.searchCatalog(m)
				if err != nil {
					m.Codec = "DD+"
					catalog, err = c.searchCatalog(m)
					if err != nil {
						return false, err
					}
				}
			}
		default:
			catalog, err = c.searchCatalog(m)
			if err != nil {
				return false, err
			}
		}

		// get the values from catalog search
		m.EntryID = catalog.ID
		m.MVAdjust = catalog.MvAdjust
		// the catalogue MV is a whole-track AVR volume change: never applied to the miniDSP (Dec 2026)
		gain = clampGain(config.GetEZBeqConfig().NormalInputGainDB)
		log.Info("BEQ MV adjustment",
			slog.String("author", catalog.Author),
			slog.Float64("catalog_mv", catalog.MvAdjust),
			slog.String("mv_mode", m.MVMode),
			slog.Float64("boost_scale_percent", m.MVBoostScalePercent),
			slog.Float64("boost_cap_db", m.MVBoostCapDB),
			slog.Float64("input_gain", gain),
		)
	} else {
		// resume: MVAdjust already holds the adjusted gain (CurrentMasterVolume), don't apply the rules twice
		gain = m.MVAdjust
		log.Debug("Skipping search for extra speed", slog.Float64("input_gain", gain))
	}

	// save the current stuff for later, used in media.resume. Store the ADJUSTED gain.
	c.CurrentMasterVolume = gain
	c.CurrentEntryID = m.EntryID
	c.CurrentMediaType = string(m.MediaType)

	if m.EntryID == "" {
		return false, errors.New("could not find catalog entry for ezbeq")
	}

	if m.DryrunMode {
		return false, fmt.Errorf("BEQ Dry run msg - Would load title %s -- codec %s -- edition: %s, ezbeq entry ID %s - author %s - catalog MV %.1f dB - input gain %.1f dB", catalog.Title, m.Codec, catalog.Edition, m.EntryID, catalog.Author, catalog.MvAdjust, gain)
	}

	m.Slots = slotsOrDefault(m.Slots)

	// same profile at the same gain already live: don't reload (avoids load/unload/load and duplicate notifications)
	if c.alreadyLoaded(m.EntryID, catalog.Author, gain, m.Devices, m.Slots) {
		log.Info("BEQ profile already loaded, not reloading",
			slog.String("entry_id", m.EntryID),
			slog.Float64("input_gain", gain),
		)
		return false, nil
	}

	// build payload
	var payload models.BeqPatchV2
	// for len m.Slots, add that many slots
	for _, k := range m.Slots {
		// append a slot to payload for each
		payload.Slots = append(payload.Slots, models.SlotsV2{
			ID:     strconv.Itoa(k),
			Gains:  []float64{gain, gain},
			Active: true,
			Mutes:  []bool{false, false},
			Entry:  m.EntryID,
		})
	}
	log.Debug("Sending BEQ payload",
		slog.Any("payload", payload),
	)
	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}

	// write payload to each device
	for _, v := range m.Devices {
		endpoint := fmt.Sprintf("/api/2/devices/%s", v)
		_, err = c.makeReq(endpoint, jsonPayload, http.MethodPatch)
		if err != nil {
			log.Debug("Error sending payload",
				slog.String("json_payload", string(jsonPayload)),
				slog.String("endpoint", endpoint),
			)
			// state on the device is unknown now: force the next load to send again
			c.setApplied(nil)
			return false, err
		}
	}

	devKey, slotKey := appliedKey(m.Devices, m.Slots)
	c.setApplied(&appliedProfile{entryID: m.EntryID, gain: gain, devices: devKey, slots: slotKey})

	return true, nil
}

// UnloadBeqProfile will unload all profiles from all devices
func (c *BeqClient) UnloadBeqProfile(m *models.BeqSearchRequest) error {
	if !config.IsBeqEnabled() {
		log.Debug("BEQ is disabled, skipping")
		return nil
	}
	if m.DryrunMode {
		return nil
	}
	log.Debug("Unloading ezBEQ profiles")

	// ezBEQ's filter DELETE clears the filters AND resets the input gains to 0 dB and unmutes (ezBEQ 2.13.x),
	// so no MV gain carries over. Use the same default slot as loading so an empty slot list still unloads.
	for _, v := range m.Devices {
		for _, k := range slotsOrDefault(m.Slots) {
			endpoint := fmt.Sprintf("/api/1/devices/%s/filter/%v", v, k)
			_, err := c.makeReq(endpoint, nil, http.MethodDelete)
			if err != nil {
				c.setApplied(nil)
				return err
			}
		}
	}
	c.setApplied(nil)

	if g := clampGain(config.GetEZBeqConfig().NormalInputGainDB); g != 0 {
		for _, v := range m.Devices {
			if err := c.setInputGain(v, slotsOrDefault(m.Slots), g); err != nil {
				return err
			}
		}
	}

	return nil
}

// setInputGain sets the input gains of the slots without loading anything
func (c *BeqClient) setInputGain(device string, slots []int, gain float64) error {
	var payload models.BeqPatchV2
	for _, k := range slots {
		payload.Slots = append(payload.Slots, models.SlotsV2{ID: strconv.Itoa(k), Gains: []float64{gain, gain}, Active: true, Mutes: []bool{false, false}})
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.makeReq(fmt.Sprintf("/api/2/devices/%s", device), body, http.MethodPatch)
	return err
}

// SearchEntries runs an ezBEQ catalogue search and returns full entries (all fields ezBEQ has, filters included,
// so placeholders without filters can be told apart)
func (c *BeqClient) SearchEntries(q url.Values) ([]beq.Entry, error) {
	if c == nil {
		return nil, errors.New("beq client is nil")
	}
	res, err := c.makeReq("/api/1/search?"+q.Encode(), nil, http.MethodGet)
	if err != nil {
		return nil, err
	}
	var out []beq.Entry
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, fmt.Errorf("ezBEQ search: %v // response: %.200s", err, string(res))
	}
	return out, nil
}

// CatalogueMeta is what the catalogue holds: its authors, languages and audio types (for the settings pickers)
type CatalogueMeta struct {
	Authors    []string `json:"authors"`
	Languages  []string `json:"languages"`
	AudioTypes []string `json:"audioTypes"`
}

// Meta asks ezBEQ for the catalogue's authors, languages and audio types
func (c *BeqClient) Meta() (CatalogueMeta, error) {
	var m CatalogueMeta
	if c == nil {
		return m, errors.New("beq client is nil")
	}
	for path, out := range map[string]*[]string{"/api/1/authors": &m.Authors, "/api/1/languages": &m.Languages, "/api/1/audiotypes": &m.AudioTypes} {
		res, err := c.makeReq(path, nil, http.MethodGet)
		if err != nil {
			return m, err
		}
		if err := json.Unmarshal(res, out); err != nil {
			return m, fmt.Errorf("ezBEQ %s: %v", path, err)
		}
	}
	return m, nil
}

// LoadEntry loads a chosen catalogue entry at the given input gain (the "normal input gain": BEQ MV is never
// applied to the miniDSP). loaded is false when exactly this entry at this gain is already live.
func (c *BeqClient) LoadEntry(m *models.BeqSearchRequest, entryID, author string, gain float64, title string) (loaded bool, err error) {
	if !config.IsBeqEnabled() {
		return false, nil
	}
	if len(m.Devices) == 0 {
		return false, fmt.Errorf("no ezbeq devices provided. Can't load")
	}
	gain = clampGain(gain)
	m.EntryID = entryID
	m.MVAdjust = gain
	c.CurrentMasterVolume = gain
	c.CurrentEntryID = entryID
	c.CurrentMediaType = string(m.MediaType)
	if m.DryrunMode {
		return false, fmt.Errorf("BEQ Dry run msg - Would load %s -- codec %s -- ezbeq entry ID %s - author %s - input gain %.1f dB", title, m.Codec, entryID, author, gain)
	}
	m.Slots = slotsOrDefault(m.Slots)
	if c.alreadyLoaded(entryID, author, gain, m.Devices, m.Slots) {
		return false, nil
	}
	if err := c.patchSlots(m.Devices, m.Slots, entryID, gain); err != nil {
		c.setApplied(nil)
		return false, err
	}
	devKey, slotKey := appliedKey(m.Devices, m.Slots)
	c.setApplied(&appliedProfile{entryID: entryID, gain: gain, devices: devKey, slots: slotKey})
	return true, nil
}

func clampGain(g float64) float64 {
	if math.IsNaN(g) || math.IsInf(g, 0) {
		return 0
	}
	g = math.Max(minInputGainDB, math.Min(maxInputGainDB, g))
	if g == 0 {
		return 0
	}
	return g
}

// patchSlots sends one entry (or none, entry "") at a gain to the slots of each device
func (c *BeqClient) patchSlots(devices []string, slots []int, entryID string, gain float64) error {
	var payload models.BeqPatchV2
	for _, k := range slots {
		payload.Slots = append(payload.Slots, models.SlotsV2{
			ID:     strconv.Itoa(k),
			Gains:  []float64{gain, gain},
			Active: true,
			Mutes:  []bool{false, false},
			Entry:  entryID,
		})
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	for _, v := range devices {
		if _, err := c.makeReq(fmt.Sprintf("/api/2/devices/%s", v), body, http.MethodPatch); err != nil {
			return err
		}
	}
	return nil
}
