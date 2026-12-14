package beqflow

import (
	"strings"
	"testing"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
)

// entries as the BEQ catalogue has them (Dec 14), and as ezBEQ returned them on Owen's Pi
func TestCatalogueWarningsReplaceEzbeqs(t *testing.T) {
	cat := `[
	 {"title":"Home Alone","digest":"a1ec7265","warning":"UHD ONLY - DO NOT USE ON BLU-RAY"},
	 {"title":"Snake Eyes: G.I. Joe Origins","digest":"97ddaac6","warning":"+3MV"},
	 {"title":"Clayface","digest":"54a30d6a","warning":" DO NOT APPLY UNTIL AFTER 20 SECONDS INTO FILM THIS CAN BREAK EQUIPMENT IF APPLIED BEFORE "},
	 {"title":"Mission to Mars","digest":"5567620e","warning":"\n    "},
	 {"title":"Fight Club","digest":"ff","warning":""}
	]`
	m, err := catalogueWarnings(strings.NewReader(cat))
	if err != nil {
		t.Fatal(err)
	}
	warnMu.Lock()
	saved := warnByDig
	warnByDig = m
	warnMu.Unlock()
	defer func() { warnMu.Lock(); warnByDig = saved; warnMu.Unlock() }()

	got := fixWarnings([]beq.Entry{
		{Title: "Home Alone", Digest: "a1ec7265", Warnings: beq.FlexList{"HD ONLY - DO NOT USE ON BLU-RA"}},
		{Title: "Snake Eyes", Digest: "97ddaac6", Warnings: beq.FlexList{"3M"}},
		{Title: "Clayface", Digest: "54a30d6a", Warnings: beq.FlexList{"DO NOT APPLY UNTIL AFTER 20 SECONDS INTO FILM THIS CAN BREAK EQUIPMENT IF APPLIED BEFORE"}},
		{Title: "Mission to Mars", Digest: "5567620e", Warnings: beq.FlexList{"   "}},
		{Title: "New BEQ", Digest: "notyet", Warnings: beq.FlexList{"ezBEQ text"}},
	})
	want := [][]string{
		{"UHD ONLY - DO NOT USE ON BLU-RAY"},
		{"+3MV"},
		{"DO NOT APPLY UNTIL AFTER 20 SECONDS INTO FILM THIS CAN BREAK EQUIPMENT IF APPLIED BEFORE"},
		{},
		{"ezBEQ text"}, // not in the catalogue copy yet: left as ezBEQ has it
	}
	for i := range got {
		if strings.Join(got[i].Warnings, "|") != strings.Join(want[i], "|") {
			t.Errorf("%s: %q, want %q", got[i].Title, got[i].Warnings, want[i])
		}
	}
}
