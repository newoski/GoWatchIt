package plex

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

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

// MovieLibraryItems lists every movie in every movie library, a page at a time
func (c *PlexClient) MovieLibraryItems(ctx context.Context) ([]LibraryItem, error) {
	res, err := c.makePlexReq(ctx, "/library/sections")
	if err != nil {
		return nil, err
	}
	var sections sectionList
	if err := xml.Unmarshal(res, &sections); err != nil {
		return nil, fmt.Errorf("plex sections: %w", err)
	}
	out := []LibraryItem{}
	for _, s := range sections.Directory {
		if s.Type != "movie" {
			continue
		}
		for start := 0; ; start += 200 {
			q := url.Values{}
			q.Set("type", "1")
			q.Set("X-Plex-Container-Start", fmt.Sprint(start))
			q.Set("X-Plex-Container-Size", "200")
			res, err := c.makePlexReq(ctx, "/library/sections/"+s.Key+"/all?"+q.Encode())
			if err != nil {
				return nil, err
			}
			var page itemList
			if err := xml.Unmarshal(res, &page); err != nil {
				return nil, fmt.Errorf("plex library %s: %w", s.Title, err)
			}
			out = append(out, page.Video...)
			if len(page.Video) < 200 {
				break
			}
		}
	}
	return out, nil
}

// episodeFile matches episode files kept as movies, e.g. "Agatha.All.Along.101.Seekest.Thou.the.Road...mkv":
// show name, then season and two-digit episode in one number
var episodeFile = regexp.MustCompile(`^([^ ]+?)\.(\d{1,2})(\d{2})\.`)

// a year in the show name, "Hawkeye.(2021).103..."
var showYear = regexp.MustCompile(`\s*\(\d{4}\)\s*`)

// EpisodeFromFileName returns show, season and episode for a "Show.101.Title" file name
func EpisodeFromFileName(path string) (show string, season, episode int, ok bool) {
	name := path
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	m := episodeFile.FindStringSubmatch(name)
	if m == nil {
		return "", 0, 0, false
	}
	// a year ("Movie.2019.") is not an episode number
	if len(m[2]+m[3]) == 4 {
		return "", 0, 0, false
	}
	// Atoi, not Sscan: Sscan reads "08" as a (bad) octal number
	season, _ = strconv.Atoi(m[2])
	episode, _ = strconv.Atoi(m[3])
	if season == 0 || episode == 0 {
		return "", 0, 0, false
	}
	show = strings.TrimSpace(showYear.ReplaceAllString(strings.NewReplacer(".", " ", "_", " ").Replace(m[1]), " "))
	return show, season, episode, true
}

// postCredits matches post-credits clips kept as movies ("Iron Man Post Credits Scene")
var postCredits = regexp.MustCompile(`(?i)\s*[-:(]?\s*(post|mid|end)[- ]?credits?( scenes?)?(\s*#\d+(\s*-\s*\d+)?)?\)?\s*$`)

// ParentOfClip returns the film title of a post-credits clip, or "" when the title isn't one
func ParentOfClip(title string) string {
	if !postCredits.MatchString(title) {
		return ""
	}
	return strings.TrimSpace(postCredits.ReplaceAllString(title, ""))
}
