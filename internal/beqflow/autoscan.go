package beqflow

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iloveicedgreentea/go-plex/internal/config"
	"github.com/iloveicedgreentea/go-plex/internal/logger"
)

// The daily library scan: new BEQs for titles not played yet reach the Matches page, and the ones that need a
// decision reach the review queue, before anyone presses play. It runs at the time set in "Scan library
// automatically" (local time), once a day; while something is playing it waits until playback stops.

const (
	autoScanWindow = time.Hour     // started up after the time + an hour: wait for tomorrow's
	stalePlay      = 6 * time.Hour // a play with no stop for this long counts as over (a missed stop)
)

var (
	autoMu      sync.Mutex
	autoDay     string // the day ("2006-01-02") the daily scan was last due
	autoPending bool   // due, waiting for playback to stop
)

// parseScanTime reads "04:00" / "4:30"; "", "off" or anything else = no daily scan
func parseScanTime(v string) (h, m int, ok bool) {
	hh, mm, found := strings.Cut(strings.TrimSpace(v), ":")
	if !found {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(hh)
	m, err2 := strconv.Atoi(mm)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// nextAutoScan is when the daily scan runs next (zero time: it's off)
func nextAutoScan(now time.Time, setting string) time.Time {
	h, m, ok := parseScanTime(setting)
	if !ok {
		return time.Time{}
	}
	due := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	autoMu.Lock()
	done := autoDay == now.Format("2006-01-02")
	autoMu.Unlock()
	if !now.Before(due) && (done || now.Sub(due) >= autoScanWindow) {
		due = due.AddDate(0, 0, 1)
	}
	return due
}

// autoScanTick decides, once a minute, whether the daily scan starts now
func autoScanTick(now time.Time, setting string, playing func() bool, start func() error) {
	log := logger.GetLogger()
	h, m, ok := parseScanTime(setting)
	autoMu.Lock()
	defer autoMu.Unlock()
	if !ok {
		autoPending = false
		return
	}
	due := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	day := now.Format("2006-01-02")
	if autoDay != day && !now.Before(due) && now.Sub(due) < autoScanWindow {
		autoDay, autoPending = day, true
	}
	if !autoPending {
		return
	}
	if playing() {
		return // checked again next minute
	}
	switch err := start(); {
	case err == nil:
		log.Info("Daily library scan started")
		autoPending = false
	case errors.Is(err, ErrScanRunning):
		autoPending = false // one is running already: that will do
	default:
		log.Warn("Daily library scan could not start; trying again in a minute", slog.Any("error", err))
	}
}

// playingNow: something is playing or paused, and its play isn't a stale leftover of a missed stop
func playingNow() bool {
	a := Active()
	return a.Playing && time.Since(time.Unix(a.Since, 0)) < stalePlay
}

// RunAutoScan checks every minute until ctx ends
func RunAutoScan(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			autoScanTick(now, config.GetEZBeqConfig().AutoScanTime, playingNow, StartScan)
		}
	}
}

// AutoScanState for the Matches page: the next daily scan (unix seconds, 0 = off) and whether it waits for
// playback to stop
func AutoScanState() (next int64, waiting bool) {
	autoMu.Lock()
	waiting = autoPending
	autoMu.Unlock()
	if n := nextAutoScan(time.Now(), config.GetEZBeqConfig().AutoScanTime); !n.IsZero() {
		next = n.Unix()
	}
	return next, waiting
}
