package plex

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/iloveicedgreentea/go-plex/models"
)

// MediaData returns Plex's full metadata (with all streams) for a library item, by key ("/library/metadata/123")
// or rating key ("123")
func (c *PlexClient) MediaData(ctx context.Context, key string) (models.MediaContainer, error) {
	mc, _, err := c.MediaDataYear(ctx, key)
	return mc, err
}

// MediaDataYear is MediaData plus the item's year as Plex has it (0 when Plex has none)
func (c *PlexClient) MediaDataYear(ctx context.Context, key string) (models.MediaContainer, int, error) {
	if !strings.HasPrefix(key, "/") {
		key = "/library/metadata/" + key
	}
	res, err := c.makePlexReq(ctx, key)
	if err != nil {
		return models.MediaContainer{}, 0, err
	}
	mc, err := parseMediaContainer(res)
	if err != nil {
		return mc, 0, err
	}
	var y struct {
		Video struct {
			Year string `xml:"year,attr"`
		} `xml:"Video"`
	}
	_ = xml.Unmarshal(res, &y)
	year, _ := strconv.Atoi(y.Video.Year)
	return mc, year, nil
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
		Key      string `xml:"key,attr"`
		Type     string `xml:"type,attr"`
		Title    string `xml:"title,attr"`
		Location []struct {
			Path string `xml:"path,attr"`
		} `xml:"Location"`
	} `xml:"Directory"`
}

// Library is a Plex library: its name, kind ("movie" or "show") and folders
type Library struct {
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	Type      string   `json:"type"`
	Locations []string `json:"locations"`
}

// Libraries lists the Plex movie and TV libraries with their folders
func (c *PlexClient) Libraries(ctx context.Context) ([]Library, error) {
	res, err := c.makePlexReq(ctx, "/library/sections")
	if err != nil {
		return nil, err
	}
	var sections sectionList
	if err := xml.Unmarshal(res, &sections); err != nil {
		return nil, fmt.Errorf("plex sections: %w", err)
	}
	out := []Library{}
	for _, s := range sections.Directory {
		if s.Type != "movie" && s.Type != "show" {
			continue
		}
		l := Library{Key: s.Key, Title: s.Title, Type: s.Type, Locations: []string{}}
		for _, loc := range s.Location {
			l.Locations = append(l.Locations, loc.Path)
		}
		out = append(out, l)
	}
	return out, nil
}

// Folders lists folders for the Media Folders picker: each library folder, and the folders below it that hold
// the given files, down to the files' own folders (sorted, no duplicates)
func Folders(libs []Library, files []string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(f string) {
		if f != "" && !seen[strings.ToLower(f)] {
			seen[strings.ToLower(f)] = true
			out = append(out, f)
		}
	}
	roots := []string{}
	for _, l := range libs {
		for _, loc := range l.Locations {
			r := normFolder(loc)
			roots = append(roots, r)
			add(r)
		}
	}
	for _, f := range files {
		p := normFolder(f)
		for _, r := range roots {
			if !strings.HasPrefix(strings.ToLower(p), strings.ToLower(r)+"/") {
				continue
			}
			dir := p[:strings.LastIndex(p, "/")]
			for d := dir; len(d) > len(r); d = d[:strings.LastIndex(d, "/")] {
				add(d)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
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

// DefaultEpisodeFilePatterns: TV episode file names, tried in order (case doesn't matter except where shown):
//
//	Show.Name.101.Title.mkv            season 1, episode 01 in one number (Disney+/WEB-DL style)
//	Show Name - S01E02 - Title.mkv     also S01.E02, S01 E02, s01e02, S01E02E03 / S01E02-E03 (first episode)
//	Show Name - 1x02 - Title.mkv
//	Show Name Season 1 Episode 2.mkv
//	S01E02 - Title.mkv / 1x02.mkv      no show in the name: the show is the folder name
const DefaultEpisodeFilePatterns = `^(?P<show>[^ ]+?)\.(?P<season>\d{1,2})(?P<episode>\d{2})\.` +
	` || (?i)^(?P<show>.+?)[ ._-]+S(?P<season>\d{1,3})[ ._-]?E(?P<episode>\d{1,3})(?:\D|$)` +
	` || (?i)^(?P<show>.+?)[ ._-]+(?P<season>\d{1,2})x(?P<episode>\d{2,3})(?:\D|$)` +
	` || (?i)^(?P<show>.+?)[ ._-]+Season[ ._-]?(?P<season>\d{1,3})[ ._-]*Episode[ ._-]?(?P<episode>\d{1,3})(?:\D|$)` +
	` || (?i)^S(?P<season>\d{1,3})[ ._-]?E(?P<episode>\d{1,3})(?:\D|$)` +
	` || (?i)^(?P<season>\d{1,2})x(?P<episode>\d{2,3})(?:\D|$)`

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

// explicitSpecial: a season 0 written out in a file name ("S00E03", "s0e3"), i.e. a special
var explicitSpecial = regexp.MustCompile(`(?i)(^|[^a-z0-9])s0+[ ._-]?e\d`)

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
		// season 0 only when written out ("S00E03", a special), never from "Show.001.Title" or a missing season
		if episode == 0 || (season == 0 && !explicitSpecial.MatchString(m[0])) {
			continue
		}
		if show == "" {
			// "S01E02 - Title.mkv": the show is the folder the file is in
			if show = ShowFromFolder(path); show == "" {
				continue
			}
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

// Folder types for the "Media folders" setting
const (
	FolderMovies = "movies" // every file is a movie (post-credits clips still found by title)
	FolderTV     = "tv"     // every file is a TV episode
	FolderBoth   = "both"   // movies and episodes together: decided per file by its name
)

// Folder is one entry of the "Media folders" setting
type Folder struct {
	Path string `json:"path"`
	Type string `json:"type"`
}

var folderTypes = map[string]string{
	"movies": FolderMovies, "movie": FolderMovies,
	"tv": FolderTV, "shows": FolderTV,
	"both": FolderBoth, "mixed": FolderBoth,
}

// ParseFolders reads the "Media folders" setting: entries "path = type", separated by ";" or new lines
func ParseFolders(text string) ([]Folder, error) {
	out := []Folder{}
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '\n' }) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		i := strings.LastIndex(line, "=")
		if i < 0 {
			return nil, fmt.Errorf("%q: write it as path = movies, tv or both", line)
		}
		path := normFolder(line[:i])
		typ, ok := folderTypes[strings.ToLower(strings.TrimSpace(line[i+1:]))]
		if !ok {
			return nil, fmt.Errorf("%q: the type must be movies, tv or both", line)
		}
		if path == "" {
			return nil, fmt.Errorf("%q: the folder is empty", line)
		}
		out = append(out, Folder{Path: path, Type: typ})
	}
	return out, nil
}

func normFolder(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), `\`, "/")
	return strings.TrimRight(s, "/")
}

// MatchFolder finds the folder entry a file is in: the folder must appear in the path as whole folder names
// (so "/media/TV" doesn't match "/media/TV Docs"), and the longest (most specific) entry wins.
func MatchFolder(path string, folders []Folder) (Folder, bool) {
	p := "/" + strings.Trim(strings.ToLower(normFolder(path)), "/") + "/"
	best, found := Folder{}, false
	for _, f := range folders {
		x := "/" + strings.Trim(strings.ToLower(f.Path), "/") + "/"
		if strings.Contains(p, x) && (!found || len(f.Path) > len(best.Path)) {
			best, found = f, true
		}
	}
	return best, found
}

// ShowFromFolder names the show for an episode file with no show in its name: the folder the file is in,
// skipping "Season 1" / "Specials" folders, without a "(2021)" year
func ShowFromFolder(path string) string {
	parts := strings.Split(normFolder(path), "/")
	for i := len(parts) - 2; i >= 0; i-- {
		d := strings.TrimSpace(parts[i])
		if d == "" || seasonDir.MatchString(d) {
			continue
		}
		return CleanShowName(d)
	}
	return ""
}

var seasonDir = regexp.MustCompile(`(?i)^(season\s*\d+|s\d+|specials)$`)
