package plex

import (
	"strconv"
	"strings"

	"github.com/iloveicedgreentea/go-plex/models"
)

// Exact codec detection.
//
// Plex records each audio track's format in technical fields: codec ("truehd", "eac3", "dca", "pcm", "ac3"),
// profile ("dolby truehd + dolby atmos", "ma + dts:x", "ma", "hra") and channels / channel layout. Those are
// read here, instead of the display name ("DCA 7.1" for a DTS:X track, "PCM 5.1" where the catalogue says
// "LPCM 5.1"), and turned into the catalogue's audio type names.

// AudioTrack is one audio stream of a file, in file order
type AudioTrack struct {
	Position             int // 0-based among the audio streams; Kodi counts the same way
	Codec                string
	Profile              string
	Channels             int
	Layout               string
	LanguageCode         string
	Title                string
	DisplayTitle         string
	ExtendedDisplayTitle string
	Selected             bool
	Default              bool
}

// AudioTracks lists a file's audio streams in file order
func AudioTracks(mc *models.MediaContainer) []AudioTrack {
	out := []AudioTrack{}
	for _, s := range mc.Video.Media.Part.Stream {
		if s.StreamType != "2" {
			continue
		}
		ch, _ := strconv.Atoi(s.Channels)
		out = append(out, AudioTrack{
			Position:             len(out),
			Codec:                strings.ToLower(strings.TrimSpace(s.Codec)),
			Profile:              strings.ToLower(strings.TrimSpace(s.Profile)),
			Channels:             ch,
			Layout:               strings.ToLower(strings.TrimSpace(s.AudioChannelLayout)),
			LanguageCode:         strings.ToLower(strings.TrimSpace(s.LanguageCode)),
			Title:                s.Title,
			DisplayTitle:         s.DisplayTitle,
			ExtendedDisplayTitle: s.ExtendedDisplayTitle,
			Selected:             s.Selected == "1",
			Default:              s.Default == "1",
		})
	}
	return out
}

// PlexTrack is the track Plex has stored as selected for the movie, else the default track, else the first.
// With PlexKodiConnect, Plex does not learn about a switch made in Kodi, so ask Kodi first when you can.
func PlexTrack(tracks []AudioTrack) (AudioTrack, bool) {
	for _, t := range tracks {
		if t.Selected {
			return t, true
		}
	}
	for _, t := range tracks {
		if t.Default {
			return t, true
		}
	}
	if len(tracks) > 0 {
		return tracks[0], true
	}
	return AudioTrack{}, false
}

// channelText is the catalogue's channel notation: "5.1", "7.1", "2.0"
func channelText(t AudioTrack) string {
	switch {
	case strings.HasPrefix(t.Layout, "7.1"):
		return "7.1"
	case strings.HasPrefix(t.Layout, "6.1"):
		return "6.1"
	case strings.HasPrefix(t.Layout, "5.1"):
		return "5.1"
	case strings.HasPrefix(t.Layout, "5.0"):
		return "5.0"
	case strings.HasPrefix(t.Layout, "4.1"):
		return "4.1"
	case strings.HasPrefix(t.Layout, "4.0"), t.Layout == "quad":
		return "4.0"
	case strings.HasPrefix(t.Layout, "3.1"):
		return "3.1"
	case strings.HasPrefix(t.Layout, "3.0"):
		return "3.0"
	case strings.HasPrefix(t.Layout, "2.1"):
		return "2.1"
	case t.Layout == "stereo", t.Layout == "2.0":
		return "2.0"
	case t.Layout == "mono", t.Layout == "1.0":
		return "1.0"
	}
	switch t.Channels {
	case 1:
		return "1.0"
	case 2:
		return "2.0"
	case 3:
		return "2.1"
	case 4:
		return "4.0"
	case 5:
		return "5.0"
	case 6:
		return "5.1"
	case 7:
		return "6.1"
	case 8:
		return "7.1"
	}
	return ""
}

// ExactCodec turns a track's technical fields into the catalogue's audio type. aliases are catalogue names that
// also describe the track, tried only if nothing matches the exact name (a "DD+" BEQ for a DD+ 5.1 track).
// ok is false when the codec isn't one the catalogue knows; the caller then falls back to the original logic.
func ExactCodec(t AudioTrack) (codec string, aliases []string, ok bool) {
	ch := channelText(t)
	atmos := strings.Contains(t.Profile, "atmos")
	switch t.Codec {
	case "truehd":
		if atmos {
			return "Atmos", nil, true
		}
		return "TrueHD " + ch, nil, ch != ""
	case "eac3":
		if atmos {
			return "DD+ Atmos", nil, true
		}
		if ch == "" {
			return "DD+", nil, true
		}
		return "DD+ " + ch, []string{"DD+"}, true
	case "dca", "dts":
		switch {
		case strings.Contains(t.Profile, "dts:x") && strings.Contains(t.Profile, "hra"):
			return "DTS:X HR", nil, true
		case strings.Contains(t.Profile, "dts:x"):
			return "DTS:X", nil, true
		case t.Profile == "ma":
			return "DTS-HD MA " + ch, nil, ch != ""
		case t.Profile == "hra":
			return "DTS-HD HR " + ch, nil, ch != ""
		case strings.Contains(t.Profile, "es"):
			return "DTS-ES " + ch, nil, ch != ""
		default:
			return "DTS " + ch, nil, ch != ""
		}
	case "ac3":
		return "DD " + ch, nil, ch != ""
	case "pcm":
		return "LPCM " + ch, nil, ch != ""
	case "aac":
		return "AAC " + ch, nil, ch != ""
	case "flac":
		return "FLAC", nil, true
	}
	return "", nil, false
}

// iso639 maps Plex's 3-letter language codes to the catalogue's language names
var iso639 = map[string][]string{
	"eng": {"English"}, "jpn": {"Japanese"}, "kor": {"Korean"}, "hin": {"Hindi"},
	"zho": {"Mandarin", "Cantonese"}, "chi": {"Mandarin", "Cantonese"}, "cmn": {"Mandarin"}, "yue": {"Cantonese"},
	"fra": {"French"}, "fre": {"French"}, "spa": {"Spanish"}, "deu": {"German"}, "ger": {"German"},
	"nor": {"Norwegian"}, "nob": {"Norwegian"}, "tam": {"Tamil"}, "rus": {"Russian"}, "tel": {"Telugu"},
	"ita": {"Italian"}, "pol": {"Polish"}, "por": {"Portuguese"}, "dan": {"Danish"}, "tur": {"Turkish"},
	"ind": {"Indonesian"}, "mal": {"Malayalam"}, "swe": {"Swedish"}, "heb": {"Hebrew"}, "fin": {"Finnish"},
	"nld": {"Dutch", "Flemish"}, "dut": {"Dutch", "Flemish"}, "ara": {"Arabic"}, "kan": {"Kannada"},
	"msa": {"Malay"}, "may": {"Malay"}, "isl": {"Icelandic"}, "ice": {"Icelandic"}, "vie": {"Vietnamese"},
	"zul": {"Zulu"}, "tha": {"Thai"}, "pan": {"Punjabi"}, "yor": {"Yoruba"}, "eus": {"Basque"},
	"baq": {"Basque"}, "ron": {"Romanian"}, "rum": {"Romanian"}, "ces": {"Czech"}, "cze": {"Czech"},
	"khm": {"Khymer"},
}

// Languages gives the catalogue language names for a Plex language code; nil when unknown
// ("und", "???" or a code the catalogue doesn't use), which the rules treat as English-preferred
func Languages(code string) []string {
	return iso639[strings.ToLower(strings.TrimSpace(code))]
}

// Resolution maps Plex's videoResolution to "uhd" / "1080p" / ""
func Resolution(videoResolution string) string {
	switch strings.ToLower(strings.TrimSpace(videoResolution)) {
	case "4k", "2160", "2160p":
		return "uhd"
	case "1080", "1080p":
		return "1080p"
	}
	return ""
}
