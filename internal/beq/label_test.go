package beq

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLabelEditionOnlyWhenNamed(t *testing.T) {
	cases := []struct{ edition, want string }{
		{"", "aron7awol · Atmos"},
		{"UHD", "aron7awol · Atmos"},
		{"Both cuts", "aron7awol · Atmos"},
		{"Theatrical", "aron7awol · Atmos"},
		{"Extended", "aron7awol · Extended · Atmos"},
		{"Director's Cut", "aron7awol · Director's Cut · Atmos"},
	}
	for _, c := range cases {
		e := Entry{ID: "1", Author: "aron7awol", Edition: c.edition, AudioTypes: []string{"Atmos"}, Language: "English"}
		if got := e.Label(); got != c.want {
			t.Errorf("edition %q: got %q, want %q", c.edition, got, c.want)
		}
	}
}

func TestLabelAmongShowsTheatricalPickedOverAnother(t *testing.T) {
	th := Entry{ID: "1", Author: "aron7awol", Edition: "Theatrical", AudioTypes: []string{"Atmos"}, Language: "English"}
	ex := Entry{ID: "2", Author: "aron7awol", Edition: "Extended", AudioTypes: []string{"Atmos"}, Language: "English"}
	if got := th.LabelAmong([]Entry{th, ex}); got != "aron7awol · Theatrical · Atmos" {
		t.Errorf("theatrical over extended: %q", got)
	}
	if got := th.LabelAmong([]Entry{th}); got != "aron7awol · Atmos" {
		t.Errorf("theatrical alone: %q", got)
	}
	blank := Entry{ID: "3", Author: "mobe1969", AudioTypes: []string{"Atmos"}, Language: "English"}
	if got := blank.LabelAmong([]Entry{blank, ex}); got != "mobe1969 · Atmos" {
		t.Errorf("no edition among others: %q", got)
	}
}

func TestEntryJSONCarriesLabel(t *testing.T) {
	e := Entry{ID: "2", Author: "aron7awol", Edition: "Extended", AudioTypes: []string{"Atmos"}, Language: "English"}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"label":"aron7awol · Extended · Atmos"`) || !strings.Contains(string(b), `"id":"2"`) {
		t.Fatalf("json: %s", b)
	}
	var back Entry
	if err := json.Unmarshal(b, &back); err != nil || back.ID != "2" || back.Edition != "Extended" {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	if b2, _ := json.Marshal(&e); string(b2) != string(b) {
		t.Fatalf("pointer marshal differs: %s", b2)
	}
}
