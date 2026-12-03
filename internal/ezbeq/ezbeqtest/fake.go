// Package ezbeqtest provides a fake ezBEQ server for tests. It keeps slot state like ezBEQ 2.13:
// a load (PATCH /api/2/devices/{name}) sets the slot's title, author, gains and makes it active,
// an unload (DELETE /api/1/devices/{name}/filter/{slot}) resets it to "Empty" with 0 dB gains.
package ezbeqtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/iloveicedgreentea/go-plex/models"
)

// Fake is a fake ezBEQ server with one device ("master") and four slots
type Fake struct {
	Server *httptest.Server

	mu       sync.Mutex
	catalog  []models.BeqCatalog
	slots    []models.BeqSlots
	searches []url.Values
	patches  []models.BeqPatchV2
	deletes  []string
}

// New starts a fake ezBEQ serving the given catalogue. It is closed when the test ends.
func New(t *testing.T, catalog []models.BeqCatalog) *Fake {
	t.Helper()
	f := &Fake{catalog: catalog}
	for _, id := range []string{"1", "2", "3", "4"} {
		f.slots = append(f.slots, emptySlot(id, id == "1"))
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.Server.Close)
	return f
}

func emptySlot(id string, active bool) models.BeqSlots {
	return models.BeqSlots{ID: id, Last: "Empty", Active: active,
		Gains: []models.BeqSlotValue{{ID: "1", Value: 0}, {ID: "2", Value: 0}}}
}

func (f *Fake) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/2/devices":
		_ = json.NewEncoder(w).Encode(map[string]models.BeqDevices{
			"master": {Name: "master", Slots: append([]models.BeqSlots(nil), f.slots...)},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/api/1/search":
		q := r.URL.Query()
		f.searches = append(f.searches, q)
		// mimic ezBEQ: filter on the query params, no ordering guarantees
		out := []models.BeqCatalog{}
		for _, e := range f.catalog {
			if q.Get("tmdbid") != "" && e.MovieDbID != q.Get("tmdbid") {
				continue
			}
			if authors := q["authors"]; len(authors) > 0 && !containsFold(authors, e.Author) {
				continue
			}
			if at := q.Get("audiotypes"); at != "" && !containsFold(e.AudioTypes, at) {
				continue
			}
			out = append(out, e)
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPatch && r.URL.Path == "/api/2/devices/master":
		body, _ := io.ReadAll(r.Body)
		var p models.BeqPatchV2
		if err := json.Unmarshal(body, &p); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.patches = append(f.patches, p)
		for _, ps := range p.Slots {
			var e *models.BeqCatalog
			for i := range f.catalog {
				if f.catalog[i].ID == ps.Entry {
					e = &f.catalog[i]
				}
			}
			for i := range f.slots {
				f.slots[i].Active = f.slots[i].ID == ps.ID
				if f.slots[i].ID != ps.ID {
					continue
				}
				f.slots[i].Gains = nil
				for gi, g := range ps.Gains {
					f.slots[i].Gains = append(f.slots[i].Gains, models.BeqSlotValue{ID: string(rune('1' + gi)), Value: g})
				}
				if e != nil {
					f.slots[i].Last = e.Title
					f.slots[i].Author = e.Author
				}
			}
		}
		_, _ = w.Write([]byte("{}"))
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/1/devices/master/filter/"):
		f.deletes = append(f.deletes, r.URL.Path)
		id := strings.TrimPrefix(r.URL.Path, "/api/1/devices/master/filter/")
		for i := range f.slots {
			f.slots[i].Active = f.slots[i].ID == id
			if f.slots[i].ID == id {
				f.slots[i] = emptySlot(id, true)
			}
		}
		_, _ = w.Write([]byte("{}"))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// SetSlot overwrites a slot's state, e.g. to simulate a change made in the ezBEQ UI or by Home Assistant
func (f *Fake) SetSlot(s models.BeqSlots) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.slots {
		if f.slots[i].ID == s.ID {
			f.slots[i] = s
		}
	}
}

// Patches returns the loads received so far
func (f *Fake) Patches() []models.BeqPatchV2 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]models.BeqPatchV2(nil), f.patches...)
}

// Deletes returns the unload request paths received so far
func (f *Fake) Deletes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deletes...)
}

// Searches returns the catalogue search queries received so far
func (f *Fake) Searches() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.searches...)
}

// Host, Port and Scheme of the fake server
func (f *Fake) Addr() (scheme, host, port string) {
	u, _ := url.Parse(f.Server.URL)
	return u.Scheme, u.Hostname(), u.Port()
}
