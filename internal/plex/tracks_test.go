package plex

import "testing"

// every codec/profile/channel combination in Owen's library (Plex scan, Dec 11 2026)
func TestExactCodecOwenLibrary(t *testing.T) {
	cases := []struct {
		codec, profile string
		ch             int
		layout, want   string
	}{
		{"ac3", "", 2, "stereo", "DD 2.0"},
		{"truehd", "dolby truehd + dolby atmos", 8, "7.1", "Atmos"},
		{"dca", "ma", 6, "5.1(side)", "DTS-HD MA 5.1"},
		{"eac3", "dolby digital plus + dolby atmos", 6, "5.1(side)", "DD+ Atmos"},
		{"truehd", "", 6, "5.1(side)", "TrueHD 5.1"},
		{"dca", "ma", 8, "7.1", "DTS-HD MA 7.1"},
		{"dca", "ma + dts:x", 8, "7.1", "DTS:X"},
		{"ac3", "", 6, "5.1(side)", "DD 5.1"},
		{"dca", "ma", 2, "stereo", "DTS-HD MA 2.0"},
		{"dca", "ma", 1, "mono", "DTS-HD MA 1.0"},
		{"pcm", "pcm_s24le", 1, "", "LPCM 1.0"},
		{"ac3", "", 1, "mono", "DD 1.0"},
		{"pcm", "pcm_s16le", 6, "5.1(side)", "LPCM 5.1"},
		{"dca", "dts", 2, "stereo", "DTS 2.0"},
		{"flac", "", 2, "stereo", "FLAC"},
		{"dca", "ma + dts:x imax", 8, "7.1", "DTS:X"},
		{"aac", "lc", 2, "stereo", "AAC 2.0"},
		{"dca", "hra", 8, "7.1", "DTS-HD HR 7.1"},
		{"truehd", "", 8, "7.1", "TrueHD 7.1"},
		{"dca", "dts", 6, "5.1(side)", "DTS 5.1"},
		{"eac3", "", 6, "5.1(side)", "DD+ 5.1"},
		{"dca", "ma", 7, "6.1", "DTS-HD MA 6.1"},
		{"dca", "ma", 5, "5.0(side)", "DTS-HD MA 5.0"},
		{"dca", "ma", 4, "4.0", "DTS-HD MA 4.0"},
		{"dca", "ma", 3, "3.0", "DTS-HD MA 3.0"},
		{"pcm", "pcm_s16le", 6, "", "LPCM 5.1"},
	}
	for _, c := range cases {
		got, _, ok := ExactCodec(AudioTrack{Codec: c.codec, Profile: c.profile, Channels: c.ch, Layout: c.layout})
		if !ok || got != c.want {
			t.Errorf("%s/%s/%d/%s: %q (ok %v), want %q", c.codec, c.profile, c.ch, c.layout, got, ok, c.want)
		}
	}
	if _, al, _ := ExactCodec(AudioTrack{Codec: "eac3", Channels: 6, Layout: "5.1(side)"}); len(al) != 1 || al[0] != "DD+" {
		t.Errorf("DD+ alias: %v", al)
	}
	if _, _, ok := ExactCodec(AudioTrack{Codec: "opus", Channels: 2}); ok {
		t.Error("unknown codec should not be ok")
	}
}

func TestPlexTrackAndLanguages(t *testing.T) {
	tr := []AudioTrack{{Position: 0, Codec: "ac3"}, {Position: 1, Codec: "truehd", Default: true}}
	if got, _ := PlexTrack(tr); got.Position != 1 {
		t.Errorf("default track: %d", got.Position)
	}
	tr[0].Selected = true
	if got, _ := PlexTrack(tr); got.Position != 0 {
		t.Errorf("selected track: %d", got.Position)
	}
	if l := Languages("zho"); len(l) != 2 {
		t.Errorf("zho: %v", l)
	}
	if l := Languages("und"); l != nil {
		t.Errorf("und: %v", l)
	}
	if Resolution("4k") != "uhd" || Resolution("1080") != "1080p" || Resolution("720") != "" {
		t.Error("resolution")
	}
}

func TestEpisodeAndClipNames(t *testing.T) {
	cases := []struct {
		file       string
		show       string
		season, ep int
		ok         bool
	}{
		{"Agatha.All.Along.108.Follow.Me.My.Friend.WEB-DL.2160p.mkv", "Agatha All Along", 1, 8, true},
		{"I.Am.Groot.101.Groot's.First.Steps.WEB-DL.2160p.mkv", "I Am Groot", 1, 1, true},
		{"/Tower/Movies/Blade Runner 2049 (2017) Remux.mkv", "", 0, 0, false},
		{"Movie.Name.2019.1080p.mkv", "", 0, 0, false},
		{"U-571 (2000) Remux 2160p HDR DTS-HD MA 5.1.mkv", "", 0, 0, false},
		{"Hawkeye.(2021).103.Echoes.BluRay.2160p.Remux.mkv", "Hawkeye", 1, 3, true},
		{"Hawkeye (2021) - S01E03 - Echoes.mkv", "Hawkeye", 1, 3, true},
		{"Moon.Knight.S01E05.Asylum.2160p.mkv", "Moon Knight", 1, 5, true},
		{"Loki S02 E04 Heart of the TVA.mkv", "Loki", 2, 4, true},
		{"loki.s01.e06.mkv", "loki", 1, 6, true},
		{"Echo - S01E01E02 - Chafa.mkv", "Echo", 1, 1, true},
		{"What If - 2x09 - What If... Peter Quill.mkv", "What If", 2, 9, true},
		{"Ms Marvel Season 1 Episode 2.mkv", "Ms Marvel", 1, 2, true},
		{"/tv/Secret Invasion/Season 01/S01E04 - Beloved.mkv", "Secret Invasion", 1, 4, true},
		{"/tv/Ironheart/1x03.mkv", "Ironheart", 1, 3, true},
		{"Avatar (2009) 1920x1080 x264.mkv", "", 0, 0, false},
		{"Se7en (1995) Remux 2160p.mkv", "", 0, 0, false},
		{"Blade Runner 2049 (2017) Remux 2160p HDR.mkv", "", 0, 0, false},
	}
	for _, c := range cases {
		s, se, ep, ok := EpisodeFromFileName(c.file)
		if ok != c.ok || s != c.show || se != c.season || ep != c.ep {
			t.Errorf("%s: %q %d %d %v", c.file, s, se, ep, ok)
		}
	}
	for title, want := range map[string]string{
		"Iron Man Post Credits Scene":                            "Iron Man",
		"Captain America Civil War Post Credits Scene #2":        "Captain America Civil War",
		"Guardians of the Galaxy Vol 2 Post Credits Scenes #1-5": "Guardians of the Galaxy Vol 2",
		"Iron Man": "",
	} {
		if got := ParentOfClip(title); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}
