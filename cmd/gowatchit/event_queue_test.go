package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iloveicedgreentea/go-plex/models"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(bytes.NewBuffer(nil), nil)) }

// a clock the test moves by hand
func fakeClock(t *testing.T) *time.Time {
	now := time.Date(2026, 12, 12, 10, 26, 0, 0, time.UTC)
	old := nowFn
	nowFn = func() time.Time { return now }
	t.Cleanup(func() { nowFn = old; lastQueue = ""; lastAt = time.Time{} })
	lastQueue, lastAt = "", time.Time{}
	return &now
}

func ev(action models.Action, title string) models.Event {
	return models.Event{Action: action, EventType: models.EventTypePlex, PlayerUUID: "shield",
		Metadata: models.Metadata{Key: "/library/metadata/1", Title: title, Type: models.MediaTypeMovie}}
}

func drain(ch chan models.Event) []string {
	out := []string{}
	for {
		select {
		case e := <-ch:
			out = append(out, string(e.Action))
		default:
			return out
		}
	}
}

func TestEnqueueEvent(t *testing.T) {
	now := fakeClock(t)
	log := quietLog()
	ch := make(chan models.Event, eventQueueSize)

	if got := enqueueEvent(log, ch, models.Event{}); got != "ignored" {
		t.Fatalf("empty event: %s", got)
	}
	if got := enqueueEvent(log, ch, ev(models.ActionPause, "American Sniper")); got != "queued" {
		t.Fatalf("pause: %s", got)
	}
	*now = now.Add(500 * time.Millisecond)
	if got := enqueueEvent(log, ch, ev(models.ActionPause, "American Sniper")); got != "duplicate" {
		t.Fatalf("second identical pause within the window: %s", got)
	}
	*now = now.Add(4 * time.Second)
	if got := enqueueEvent(log, ch, ev(models.ActionPause, "American Sniper")); got != "queued" {
		t.Fatalf("same pause after the window: %s", got)
	}
	if got := enqueueEvent(log, ch, ev(models.ActionResume, "American Sniper")); got != "queued" {
		t.Fatalf("resume right after a pause: %s", got)
	}
	if got := drain(ch); fmt.Sprint(got) != "[pause pause resume]" {
		t.Fatalf("queue %v", got)
	}

	// a full queue drops the oldest waiting event, never the newest
	small := make(chan models.Event, 2)
	for i, a := range []models.Action{models.ActionPlay, models.ActionPause, models.ActionStop} {
		*now = now.Add(time.Duration(i+1) * time.Second)
		enqueueEvent(log, small, ev(a, "X"))
	}
	if got := drain(small); fmt.Sprint(got) != "[pause stop]" {
		t.Fatalf("full queue kept %v", got)
	}
}

// Owen's log, 10:26:24-28: two resume webhooks, two stop webhooks, then four collection webhooks, all arriving while
// GoWatchIt was still handling the first resume. The old one-event queue was left holding an empty collection event
// and the stop was lost; now the stop must be waiting, once.
func TestStopSurvivesCollectionWebhooks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := fakeClock(t)
	ch := make(chan models.Event, eventQueueSize)
	r := gin.New()
	r.POST("/api/webhook", func(c *gin.Context) { processWebhook(c.Request.Context(), ch, c) })

	send := func(event, mediaType string) {
		*now = now.Add(20 * time.Millisecond)
		payload := map[string]any{"event": event, "user": true, "owner": true, "Account": map[string]any{"id": 1, "title": "newoski"},
			"Server": map[string]any{"title": "Tower", "uuid": "srv"}, "Player": map[string]any{"local": true, "publicAddress": "192.168.50.234", "title": "SHIELD", "uuid": "shield"},
			"Metadata": map[string]any{"librarySectionType": "movie", "ratingKey": "10792", "key": "/library/metadata/10792", "type": mediaType,
				"title": "American Sniper", "year": 2014, "Guid": []map[string]string{{"id": "tmdb://190859"}}}}
		if mediaType == "collection" {
			payload["Metadata"] = map[string]any{"type": "collection", "title": "American Sniper Collection", "key": "/library/collections/5"}
		}
		js, _ := json.Marshal(payload)
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		_ = w.WriteField("payload", string(js))
		_ = w.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/webhook", &body)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: HTTP %d %s", event, mediaType, rec.Code, rec.Body.String())
		}
	}
	send("media.resume", "movie")
	send("media.resume", "movie")
	send("collection.ignored", "collection") // Plex's collection webhooks for the same film
	send("collection.ignored", "collection")
	send("media.stop", "movie")
	send("media.stop", "movie")
	send("collection.ignored", "collection")
	send("collection.ignored", "collection")

	if got := drain(ch); fmt.Sprint(got) != "[resume stop]" {
		t.Fatalf("queue after the burst: %v (want the resume and the stop, once each)", got)
	}
}
