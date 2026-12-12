package plex

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func fakeLibrary(t *testing.T, movies, episodes int) *PlexClient {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/library/sections":
			fmt.Fprint(w, `<MediaContainer><Directory key="1" type="movie" title="Movies"/><Directory key="2" type="show" title="TV Shows"/><Directory key="3" type="movie" title="Concerts"/></MediaContainer>`)
		case "/library/sections/1/all", "/library/sections/2/all", "/library/sections/3/all":
			n := movies
			if r.URL.Path == "/library/sections/2/all" {
				n = episodes
				if r.URL.Query().Get("type") != "4" {
					t.Errorf("TV listing type %q", r.URL.Query().Get("type"))
				}
			}
			if r.URL.Path == "/library/sections/3/all" {
				n = 3
			}
			start, _ := strconv.Atoi(r.URL.Query().Get("X-Plex-Container-Start"))
			size, _ := strconv.Atoi(r.URL.Query().Get("X-Plex-Container-Size"))
			fmt.Fprintf(w, `<MediaContainer totalSize="%d">`, n)
			for i := start; i < n && i < start+size; i++ {
				fmt.Fprintf(w, `<Video ratingKey="%s%d" title="t%d"/>`, r.URL.Path[18:19], i, i)
			}
			fmt.Fprint(w, `</MediaContainer>`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	pc, _ := NewClient(u.Scheme, u.Hostname(), u.Port())
	pc.HTTPClient.RetryMax = 0
	pc.HTTPClient.Logger = nil
	return pc
}

func TestLibraryItems(t *testing.T) {
	pc := fakeLibrary(t, 400, 201)
	ctx := context.Background()
	all, err := pc.LibraryItems(ctx, "movie", "")
	if err != nil || len(all) != 403 {
		t.Fatalf("all movie libraries: %d %v", len(all), err)
	}
	one, err := pc.LibraryItems(ctx, "movie", " movies ")
	if err != nil || len(one) != 400 || one[0].Library != "Movies" {
		t.Fatalf("named library: %d %v", len(one), err)
	}
	eps, err := pc.LibraryItems(ctx, "episode", "")
	if err != nil || len(eps) != 201 {
		t.Fatalf("episodes: %d %v", len(eps), err)
	}
	none, err := pc.LibraryItems(ctx, "episode", "none")
	if err != nil || len(none) != 0 {
		t.Fatalf("none: %d %v", len(none), err)
	}
	if _, err := pc.LibraryItems(ctx, "movie", "Movies, 4K Movies"); err == nil {
		t.Fatal("a library name that doesn't exist should be reported")
	}
}

func TestPatternsAndPaths(t *testing.T) {
	if _, err := Patterns("(", ""); err == nil {
		t.Fatal("bad pattern accepted")
	}
	p, err := Patterns(`a || b`, "")
	if err != nil || len(p) != 2 {
		t.Fatalf("%v %d", err, len(p))
	}
	folders, err := ParseFolders(" /movies/Marvel Cinematic Universe Collection (The Multiverse Saga) = both ;\n/movies = movies; /tv/ = TV")
	if err != nil || len(folders) != 3 || folders[2].Type != FolderTV {
		t.Fatalf("parse: %v %+v", err, folders)
	}
	for path, want := range map[string]string{
		"/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)/Disney+/Loki/Loki.101.Glorious.Purpose.mkv": FolderBoth,
		`\\TOWER\movies\Heat (1995)\Heat (1995).mkv`: FolderMovies,
		"/tv/Hawkeye/Season 01/Hawkeye - S01E01.mkv": FolderTV,
		"/tv docs/x.mkv": "",
	} {
		f, ok := MatchFolder(path, folders)
		if (want == "" && ok) || (want != "" && f.Type != want) {
			t.Errorf("%s: %+v %v", path, f, ok)
		}
	}
	for _, bad := range []string{"/movies", "/movies = films", " = tv"} {
		if _, err := ParseFolders(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if s, se, ep, ok := EpisodeFromFileName("Room.237.2012.1080p.mkv"); ok {
		t.Logf("known limitation: %s %d %d (dotted movie names with a 3-digit number)", s, se, ep)
	}
}

func TestLibrariesAndFolders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<MediaContainer><Directory key="1" type="movie" title="Movies"><Location path="/movies"/></Directory>`+
			`<Directory key="2" type="show" title="TV"><Location path="/tv"/><Location path="/tv2"/></Directory>`+
			`<Directory key="3" type="artist" title="Music"><Location path="/music"/></Directory></MediaContainer>`)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	pc, _ := NewClient(u.Scheme, u.Hostname(), u.Port())
	pc.HTTPClient.RetryMax = 0
	libs, err := pc.Libraries(context.Background())
	if err != nil || len(libs) != 2 || len(libs[1].Locations) != 2 {
		t.Fatalf("%v %+v", err, libs)
	}
	got := Folders(libs, []string{
		"/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)/Disney+/Loki/Loki.101.Glorious.Purpose.mkv",
		"/movies/Heat (1995)/Heat (1995).mkv",
		"/elsewhere/x.mkv",
	})
	want := []string{
		"/movies", "/movies/Heat (1995)", "/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)",
		"/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)/Disney+",
		"/movies/Marvel Cinematic Universe Collection (The Multiverse Saga)/Disney+/Loki", "/tv", "/tv2",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("folders:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// "S00E03" is a special (season 0, written out); "Show.001.Title" and a missing season are not
func TestSeasonZeroFileNames(t *testing.T) {
	show, se, ep, ok := EpisodeFromFileName("/tv/Band of Brothers/Specials/Band.of.Brothers.S00E03.We.Stand.Alone.Together.BluRay.1080p.Remux.mkv")
	if !ok || show != "Band of Brothers" || se != 0 || ep != 3 {
		t.Fatalf("S00E03: %q %d %d %v", show, se, ep, ok)
	}
	if _, se, ep, ok := EpisodeFromFileName("/tv/The Pacific/The Pacific - s00e99 - He Has Seen War.mkv"); !ok || se != 0 || ep != 99 {
		t.Fatalf("s00e99: %d %d %v", se, ep, ok)
	}
	for _, name := range []string{"/movies/Agent.001.Origins.mkv", "/movies/Show.000.Pilot.mkv", "/movies/Room.237.2012.1080p.mkv"} {
		if s, se, ep, ok := EpisodeFromFileName(name); ok && se == 0 {
			t.Fatalf("%s read as a special: %q %d %d", name, s, se, ep)
		}
	}
}
