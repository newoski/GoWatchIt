package main

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/models"
)

// eventQueueSize: webhooks waiting to be handled, in order. It used to be 1, with each new webhook pushing out the
// one waiting: Plex sends a webhook for a film's collection right after the film's own, so a stop could be pushed
// out by the (ignored) collection webhook and the BEQ stayed loaded after the film stopped.
const eventQueueSize = 32

// duplicateWindow: Plex can deliver the same webhook twice (one per webhook URL configured, or a retry); the copy
// is dropped so a pause/resume doesn't unload and reload twice.
const duplicateWindow = 3 * time.Second

var (
	queueMu   sync.Mutex
	lastQueue string
	lastAt    time.Time
	nowFn     = time.Now
)

func eventKey(e models.Event) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s", e.EventType, e.Action, e.PlayerUUID, e.Metadata.Key, e.Metadata.Title)
}

// enqueueEvent puts a webhook's event on the queue. Ignored webhooks (empty events: unsupported media types such
// as collections, filtered players or accounts, TV with TV BEQ off) are never queued, and an exact repeat of the
// last event within duplicateWindow is dropped. Only when the queue is full is the oldest waiting event dropped.
// It returns what happened, for the log.
func enqueueEvent(log *slog.Logger, ch chan models.Event, e models.Event) string {
	if e == (models.Event{}) {
		return "ignored"
	}
	queueMu.Lock()
	defer queueMu.Unlock()
	key, now := eventKey(e), nowFn()
	if key == lastQueue && now.Sub(lastAt) < duplicateWindow {
		log.Debug("Duplicate webhook dropped", slog.String("action", string(e.Action)), slog.String("title", e.Metadata.Title))
		return "duplicate"
	}
	lastQueue, lastAt = key, now
	for {
		select {
		case ch <- e:
			return "queued"
		default:
		}
		select {
		case old := <-ch:
			log.Warn("Event queue full, dropping the oldest waiting event",
				slog.String("action", string(old.Action)), slog.String("title", old.Metadata.Title))
		default:
		}
	}
}
