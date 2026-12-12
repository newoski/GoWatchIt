package beqflow

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sync"

	"github.com/iloveicedgreentea/go-plex/internal/beq"
)

// threadcuts.json: blank (no cut named) BEQs that their author said, in the AVS BEQ thread, are also good for
// another cut. Keyed by the AVS post id the BEQ was published in; the value is the cuts named.
//
//go:embed threadcuts.json
var threadCutsJSON []byte

var (
	threadCutsOnce   sync.Once
	threadCutsByPost map[string][]string
)

var avsPost = regexp.MustCompile(`post-?(\d+)`)

// ThreadCuts maps the given entries' IDs to the cuts the thread confirms for them
func ThreadCuts(entries []beq.Entry) map[string][]string {
	threadCutsOnce.Do(func() {
		threadCutsByPost = map[string][]string{}
		_ = json.Unmarshal(threadCutsJSON, &threadCutsByPost)
	})
	out := map[string][]string{}
	for _, e := range entries {
		for _, m := range avsPost.FindAllStringSubmatch(e.AVS, -1) {
			if cuts, ok := threadCutsByPost[m[1]]; ok {
				out[e.ID] = append(out[e.ID], cuts...)
			}
		}
	}
	return out
}
