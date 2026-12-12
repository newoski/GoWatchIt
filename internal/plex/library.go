package plex

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/iloveicedgreentea/go-plex/models"
)

// MediaData returns Plex's full metadata (with all streams) for a library item, by key ("/library/metadata/123")
// or rating key ("123")
func (c *PlexClient) MediaData(ctx context.Context, key string) (models.MediaContainer, error) {
	if !strings.HasPrefix(key, "/") {
		key = "/library/metadata/" + key
	}
	res, err := c.makePlexReq(ctx, key)
	if err != nil {
		return models.MediaContainer{}, err
	}
	return parseMediaContainer(res)
}

// EditionOf returns the file's edition: Plex's edition title, else the {edition-...} tag in the file name.
// Unlike GetEdition it never guesses from other words in the file name, and keeps the full name.
func EditionOf(mc *models.MediaContainer) string {
	if e := strings.TrimSpace(mc.Video.EditionTitle); e != "" {
		return e
	}
	if m := plexEditionTag.FindStringSubmatch(mc.Video.Media.Part.File); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// TMDBOf returns the TMDB id from the item's Guid list
func TMDBOf(mc *models.MediaContainer) string {
	for _, g := range mc.Video.Guid {
		if strings.HasPrefix(g.ID, "tmdb://") {
			return strings.TrimPrefix(g.ID, "tmdb://")
		}
	}
	return ""
}

// LibraryItem is a movie in a Plex library listing
type LibraryItem struct {
	RatingKey string `xml:"ratingKey,attr"`
	Title     string `xml:"title,attr"`
	Year      int    `xml:"year,attr"`
	Type      string `xml:"type,attr"`
	Library   string `xml:"-"`
}

type sectionList struct {
	Directory []struct {
		Key   string `xml:"key,attr"`
		Type  string `xml:"type,attr"`
		Title string `xml:"title,attr"`
	} `xml:"Directory"`
}

type itemList struct {
	TotalSize int           `xml:"totalSize,attr"`
	Video     []LibraryItem `xml:"Video"`
}

// LibraryItems lists every item of the given Plex type ("movie" or "episode") in the libraries of that kind.
// names limits it to those library names (comma separated, case-insensitive); blank means all, "none" means none.
func (c *PlexClient) LibraryItems(ctx context.Context, kind, names string) ([]LibraryItem, error) {
	sectionType, itemType := "movie", "1"
	if kind == "episode" {
		sectionType, itemType = "show", "4"
	}
	want := map[string]bool{}
	for _, n := range strings.Split(names, ",") {
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" {
			want[n] = true
		}
	}
	if want["none"] {
		return nil, nil
	}
	res, err := c.makePlexReq(ctx, "/library/sections")
	if err != nil {
		return nil, err
	}
	var sections sectionList
	if err := xml.Unmarshal(res, &sections); err != nil {
		return nil, fmt.Errorf("plex sections: %w", err)
	}
	out := []LibraryItem{}
	found := map[string]bool{}
	for _, s := range sections.Directory {
		if s.Type != sectionType {
			continue
		}
		if len(want) > 0 && !want[strings.ToLower(strings.TrimSpace(s.Title))] {
			continue
		}
		found[strings.ToLower(strings.TrimSpace(s.Title))] = true
		const size = 200
		for start := 0; ; start += size {
			q := url.Values{}
			q.Set("type", itemType)
			q.Set("X-Plex-Container-Start", fmt.Sprint(start))
			q.Set("X-Plex-Container-Size", fmt.Sprint(size))
			res, err := c.makePlexReq(ctx, "/library/sections/"+s.Key+"/all?"+q.Encode())
			if err != nil {
				return nil, err
			}
			var page itemList
			if err := xml.Unmarshal(res, &page); err != nil {
				return nil, fmt.Errorf("plex library %s: %w", s.Title, err)
			}
			for i := range page.Video {
				page.Video[i].Library = s.Title
			}
			out = append(out, page.Video...)
			if len(page.Video) < size || (page.TotalSize > 0 && start+size >= page.TotalSize) {
				break
			}
		}
	}
	for n := range want {
		if !found[n] {
			return out, fmt.Errorf("no Plex %s library named %q", sectionType, n)
		}
	}
	return out, nil
}

// MovieLibraryItems lists every movie in every movie library
func (c *PlexClient) MovieLibraryItems(ctx context.Context) ([]LibraryItem, error) {
	return c.LibraryItems(ctx, "movie", "")
}

// DefaultEpisodeFilePatterns: episode files kept as movies. "Agatha.All.Along.101.Seekest.Thou.the.Road...mkv"
// (show, then season and two-digit episode in one number) and "Show Name - S01E02 - Title.mkv"
const DefaultEpisodeFilePatterns = `^(?P<show>[^ ]+?)\.(?P<season>\d{1,2})(?P<episode>\d{2})\. || (?i)^(?P<show>.+?)[ ._-]+S(?P<season>\d{1,2})E(?P<episode>\d{1,3})\b`

// DefaultClipTitlePatterns: post-credits clips kept as movies ("Iron Man Post Credits Scene #2")
const DefaultClipTitlePatterns = `(?i)\s*[-:(]?\s*(post|mid|end)[- ]?credits?( scenes?)?(\s*#\d+(\s*-\s*\d+)?)?\)?\s*$`

var (
	patMu    sync.Mutex
	patCache = map[string][]*regexp.Regexp{}
)

// Patterns compiles a " || " separated list of regular expressions (cached); bad ones are returned as errors
func Patterns(list, fallback string) ([]*regexp.Regexp, error) {
	if strings.TrimSpace(list) == "" {
		list = fallback
	}
	patMu.Lock()
	defer patMu.Unlock()
	if r, ok := patCache[list]; ok {
		return r, nil
	}
	out := []*regexp.Regexp{}
	for _, p := range strings.Split(list, "||") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		r, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %w", p, err)
		}
		out = append(out, r)
	}
	patCache[list] = out
	return out, nil
}

// a year in the show name, "Hawkeye.(2021).103..."
var showYear = regexp.MustCompile(`\s*\(\d{4}\)\s*`)

// CleanShowName drops dots/underscores and a "(2021)" year from a show name
func CleanShowName(s string) string {
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	return strings.Join(strings.Fields(showYear.ReplaceAllString(s, " ")), " ")
}

// EpisodeFromFileName returns show, season and episode for an episode file kept as a movie, using the default
// patterns
func EpisodeFromFileName(path string) (show string, season, episode int, ok bool) {
	pats, _ := Patterns("", DefaultEpisodeFilePatterns)
	return EpisodeFromFileNameWith(path, pats)
}

// EpisodeFromFileNameWith returns show, season and episode using the given patterns (named groups show, season,
// episode); the first that matches wins
func EpisodeFromFileNameWith(path string, pats []*regexp.Regexp) (show string, season, episode int, ok bool) {
	name := path
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	for _, re := range pats {
		m := re.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		get := func(g string) string {
			if i := re.SubexpIndex(g); i > 0 {
				return m[i]
			}
			return ""
		}
		sn, en := get("season"), get("episode")
		// a year ("Movie.2019.") is not an episode number
		if len(sn+en) == 4 && (strings.HasPrefix(sn+en, "19") || strings.HasPrefix(sn+en, "20")) {
			continue
		}
		// Atoi, not Sscan: Sscan reads "08" as a (bad) octal number
		season, _ = strconv.Atoi(sn)
		episode, _ = strconv.Atoi(en)
		show = CleanShowName(get("show"))
		if season == 0 || episode == 0 || show == "" {
			continue
		}
		return show, season, episode, true
	}
	return "", 0, 0, false
}

// ParentOfClip returns the film title of a post-credits clip, or "" when the title isn't one (default patterns)
func ParentOfClip(title string) string {
	pats, _ := Patterns("", DefaultClipTitlePatterns)
	return ParentOfClipWith(title, pats)
}

// ParentOfClipWith returns the film title of a post-credits clip using the given patterns
func ParentOfClipWith(title string, pats []*regexp.Regexp) string {
	for _, re := range pats {
		if re.MatchString(title) {
			if p := strings.TrimSpace(re.ReplaceAllString(title, "")); p != "" {
				return p
			}
		}
	}
	return ""
}

// PathMatches reports whether a file path starts with or contains one of the comma separated paths (case and
// slash direction ignored)
func PathMatches(path, list string) bool {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), `\`, "/")) }
	p := norm(path)
	for _, x := range strings.Split(list, ",") {
		if x = norm(x); x != "" && strings.Contains(p, x) {
			return true
		}
	}
	return false
}

// ShowFromTVPath names the show for a file in one of the TV folders (comma separated): the first folder below
// the TV folder ("/Movies/Series/Loki (2021)/Loki ep 1.mkv" -> "Loki"), else the file name without its
// extension. "" when the path isn't in a TV folder.
func ShowFromTVPath(path, list string) string {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), `\`, "/")) }
	p := strings.ReplaceAll(path, `\`, "/")
	lp := strings.ToLower(p)
	for _, x := range strings.Split(list, ",") {
		x = strings.TrimRight(norm(x), "/")
		if x == "" {
			continue
		}
		i := strings.Index(lp, x)
		if i < 0 {
			continue
		}
		rest := strings.TrimLeft(p[i+len(x):], "/")
		if j := strings.Index(rest, "/"); j > 0 {
			return CleanShowName(strings.ReplaceAll(rest[:j], ".", " "))
		}
		if k := strings.LastIndex(rest, "."); k > 0 {
			rest = rest[:k]
		}
		return CleanShowName(rest)
	}
	return ""
}
