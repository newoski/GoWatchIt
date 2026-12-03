package models

import "encoding/json"

type BeqSearchRequest struct {
	TMDB            string
	Year            int
	Codec           CodecName
	PreferredAuthor string // comma separated priority list, see EZBEQConfig.PreferredAuthor
	BlacklistAuthor string // comma separated, never loaded
	Edition         Edition
	SkipSearch      bool
	EntryID         string
	// MVAdjust is the catalog's master volume adjustment as published by the BEQ author.
	// When SkipSearch is used (resume), it must hold the already ADJUSTED gain instead,
	// i.e. BeqClient.CurrentMasterVolume, and is sent as-is without applying the MV rules again.
	MVAdjust float64
	// MV rules, see EZBEQConfig
	MVMode              string
	MVBoostScalePercent float64
	MVBoostCapDB        float64
	DryrunMode          bool
	MediaType           MediaType
	Devices             []string
	Slots               []int
	Title               string
}

type BeqCatalog struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	SortTitle  string   `json:"sortTitle"`
	Year       int      `json:"year"`
	AudioTypes []string `json:"audioTypes"`
	Digest     string   `json:"digest"`
	MvAdjust   float64  `json:"mvAdjust"`
	Edition    string   `json:"edition"`
	MovieDbID  string   `json:"theMovieDB"`
	Author     string   `json:"author"`
}

type BeqDevices struct {
	Name         string     `json:"name"`
	MasterVolume float64    `json:"mastervolume"`
	Mute         bool       `json:"mute"`
	Slots        []BeqSlots `json:"slots"`
}

type BeqSlots struct {
	ID     string  `json:"id"`
	Last   string  `json:"last"`
	Active bool    `json:"active"`
	Gain1  float64 `json:"gain1"`
	Gain2  float64 `json:"gain2"`
	Mute1  bool    `json:"mute1"`
	Mute2  bool    `json:"mute2"`
	// ezBEQ 2.x: author of the loaded entry and the per input gains
	Author string         `json:"author"`
	Gains  []BeqSlotValue `json:"gains"`
}

// BeqSlotValue is one item of a slot's gains in the ezBEQ device status. ezBEQ 2.x reports
// {"id": "1", "value": -3.0}; older versions report a plain number. Both are accepted.
type BeqSlotValue struct {
	ID    string  `json:"id"`
	Value float64 `json:"value"`
}

func (v *BeqSlotValue) UnmarshalJSON(b []byte) error {
	var n float64
	if err := json.Unmarshal(b, &n); err == nil {
		*v = BeqSlotValue{Value: n}
		return nil
	}
	type plain BeqSlotValue
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*v = BeqSlotValue(p)
	return nil
}

type BeqPatchV2 struct {
	Mute         bool      `json:"mute"`
	MasterVolume float64   `json:"masterVolume"`
	Slots        []SlotsV2 `json:"slots"`
}
type SlotsV2 struct {
	ID     string    `json:"id"`
	Active bool      `json:"active"`
	Gains  []float64 `json:"gains"`
	Mutes  []bool    `json:"mutes"`
	Entry  string    `json:"entry"`
}

type BeqPatchV1 struct {
	Mute         bool      `json:"mute"`
	MasterVolume float64   `json:"masterVolume"`
	Slots        []SlotsV1 `json:"slots"`
}
type SlotsV1 struct {
	ID     string    `json:"id"`
	Active bool      `json:"active"`
	Gains  []float64 `json:"gains"`
	Mutes  []bool    `json:"mutes"`
	Entry  string    `json:"entry"`
}
