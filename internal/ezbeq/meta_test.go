package ezbeq

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
)

func TestMeta(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/1/authors":
			_, _ = w.Write([]byte(`["aron7awol","mobe1969"]`))
		case "/api/1/languages":
			_, _ = w.Write([]byte(`["English","Japanese"]`))
		case "/api/1/audiotypes":
			_, _ = w.Write([]byte(`["Atmos","DTS-HD MA 5.1"]`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	hc := retryablehttp.NewClient()
	hc.RetryMax, hc.Logger = 0, nil
	c := &BeqClient{Scheme: u.Scheme, ServerURL: u.Hostname(), Port: u.Port(), HTTPClient: hc}
	m, err := c.Meta()
	if err != nil || len(m.Authors) != 2 || m.Languages[1] != "Japanese" || m.AudioTypes[0] != "Atmos" {
		t.Fatalf("%v %+v", err, m)
	}
}
