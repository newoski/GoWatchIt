package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/iloveicedgreentea/go-plex/internal/beqflow"
	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/ezbeq"
	"github.com/iloveicedgreentea/go-plex/internal/homeassistant"
	"github.com/iloveicedgreentea/go-plex/internal/plex"

	"github.com/iloveicedgreentea/go-plex/internal/logger"
	"github.com/iloveicedgreentea/go-plex/internal/mediaplayer"
	"github.com/iloveicedgreentea/go-plex/models"
)

func initializeMediaClient(event *models.Event) (mediaplayer.MediaAPIClient, error) {
	// For Plex
	if event.EventType == models.EventTypePlex && config.IsPlexEnabled() {
		return plex.NewClient(
			config.GetPlexScheme(),
			config.GetPlexUrl(),
			config.GetPlexPort(),
		)
	}

	// For Jellyfin
	if event.EventType == models.EventTypeJellyfin && config.IsJellyfinEnabled() {
		// TODO: Implement Jellyfin client
		return nil, nil
	}

	// TODO: home assistant
	if event.EventType == models.EventTypeHomeAssistant && config.IsHomeAssistantEnabled() {
		return nil, nil
	}

	return nil, fmt.Errorf("unsupported server type for Event: %s", event.ServerUUID)
}

func getClient(payload *models.Event) (client mediaplayer.MediaAPIClient, err error) {
	if payload.Client == nil {
		var err error
		payload.Client, err = initializeMediaClient(payload)
		if err != nil {
			return nil, fmt.Errorf("error initializing media client: %v", err)
		}
	}
	client, ok := payload.Client.(mediaplayer.MediaAPIClient)
	if !ok {
		return nil, fmt.Errorf("error checking client is MediaAPIClient : %v - payload client is %v", payload, payload.Client)
	}

	return client, nil
}

func eventHandler(ctx context.Context, c <-chan models.Event) {
	log := logger.GetLoggerFromContext(ctx)
	var currentCancel context.CancelFunc

	// Make sure we cleanup on exit
	defer func() {
		if currentCancel != nil {
			currentCancel()
		}
	}()

	for payload := range c {
		// If we have a current operation, cancel it
		if currentCancel != nil {
			log.Debug("New event received, cancelling current operation")
			currentCancel()
			currentCancel = nil
		}

		// check if event is empty
		if payload == (models.Event{}) {
			log.Debug("Empty event received, skipping")
			continue
		}

		log.Debug("Received event", slog.Any("event", payload))

		client, err := getClient(&payload)
		if err != nil {
			log.Error("Error getting client for payload", slog.Any("error", err))
			continue
		}

		// init common clients
		log.Debug("Creating clients...")
		beqClient, err := ezbeq.NewClient()
		if err != nil {
			log.Error("Error creating beq client",
				slog.Any("error", err),
			)
			continue
		}

		homeAssistantClient, err := homeassistant.NewClient()
		if err != nil {
			log.Error("Error creating HA client",
				slog.Any("error", err),
			)
			continue
		}

		// Create a new context for each event, but don't cancel it immediately
		eventCtx, eventCancel := context.WithCancel(ctx)
		currentCancel = eventCancel

		// Use a WaitGroup to ensure all goroutines complete before moving to the next event
		var wg sync.WaitGroup

		// Process the event in a separate goroutine
		// wg can be used inside eventrouter and its functions if it needs to block this coroutine but Handlers must not wait on this wg or it will halt
		wg.Add(1)
		go func(p models.Event) {
			defer wg.Done()
			defer eventCancel() // Ensure the context is canceled when this goroutine exits

			log := logger.GetLoggerFromContext(eventCtx)

			// Get edition
			edition, err := client.GetEdition(eventCtx, &payload)
			if err != nil {
				log.Warn("Error getting edition", slog.Any("error", err))
				edition = models.EditionUnknown
			}

			// get codec
			// TODO: avr or session confic
			// slower but more accurate especially with atmos
			// TODO: implement avr stuff
			// if useAvrCodec {
			// p.SearchRequest.Codec, err = checkAvrCodec(client, haClient, avrClient, payload, data)
			// // if it failed, get codec data from client
			// if err != nil {
			// log.Warnf("error getting codec from AVR, falling back to client: %s", err)
			// m.Codec, err = client.GetAudioCodec(data)
			// if err != nil {
			// log.Errorf("error getting codec from plex, can't continue: %s", err)
			// return
			// }
			// }
			// } else {
			// log.Debug("Using plex to get codec")
			// // TODO: try session data then fallback to lookup
			// m.Codec, err = client.GetAudioCodec(data)
			// if err != nil {
			// log.Errorf("error getting codec from plex, can't continue: %s", err)
			// return
			// }
			// }
			// TODO: use config to get which kind of codec but insice this func
			// the original codec guess: only used if the new selection can't run (not Plex); the new selection
			// reads the playing track itself
			codec, err := client.GetAudioCodec(eventCtx, &payload)
			if err != nil {
				log.Warn("Original codec logic found no codec", slog.Any("error", err))
				codec = ""
			}
			var searchRequest *models.BeqSearchRequest
			if beqClient != nil {
				// Create BEQ search request
				searchRequest = beqClient.NewRequest(eventCtx, false, payload.Metadata.Year, payload.Metadata.Type, edition, payload.Metadata.TMDB, codec)
				if searchRequest == nil {
					log.Error("Error creating BEQ search request. Unable to proceed with BEQ operations. Check your config.")
					return
				}
				log.Debug("created new searchRequest", slog.Any("searchRequest", searchRequest))
				// No blanket unload here any more. It made every event (including media.scrobble at ~90 % of a
				// movie) unload the BEQ, and every play/resume unload and reload it (load, unload, load and a
				// second notification). Pause/stop unload in their handlers; play replaces the slot, and unloads
				// for safety if the new title can't be loaded.
			}

			// Route event with a copy of the payload
			eventRouter(eventCtx, &p, &wg, client, beqClient, homeAssistantClient, searchRequest)
		}(payload)

		// Wait for all goroutines to complete before processing the next event
		// this prevents thrash
		wg.Wait()
	}
}

func eventRouter(ctx context.Context, event *models.Event, wg *sync.WaitGroup, client mediaplayer.MediaAPIClient, beqClient *ezbeq.BeqClient, homeAssistantClient *homeassistant.HomeAssistantClient, searchRequest *models.BeqSearchRequest) {
	log := logger.GetLoggerFromContext(ctx)
	switch event.Action {
	case models.ActionPlay, models.ActionResume:
		// Plex: the new BEQ selection (rules, review queue, Kodi playing track); anything else: the original path
		if pc, ok := client.(*plex.PlexClient); ok {
			if err := beqflow.Play(ctx, event, pc, beqClient, homeAssistantClient, searchRequest); err != nil {
				log.Error("Error handling play event", slog.Any("error", err))
			}
			return
		}
		err := mediaplayer.HandlePlay(ctx, event, wg, beqClient, homeAssistantClient, searchRequest)
		if err != nil {
			log.Error("Error handling play event", slog.Any("error", err))
		}
	case models.ActionPause:
		beqflow.StopWatching()
		err := mediaplayer.HandlePause(ctx, event, wg, beqClient, homeAssistantClient, searchRequest)
		if err != nil {
			log.Error("Error handling pause event", slog.Any("error", err))
		}
	case models.ActionStop:
		beqflow.StopWatching()
		err := mediaplayer.HandleStop(ctx, event, wg, beqClient, homeAssistantClient, searchRequest)
		if err != nil {
			log.Error("Error handling stop event", slog.Any("error", err))
		}
	case models.ActionScrobble:
		log.Debug("Scrobble event received")
	}
}
