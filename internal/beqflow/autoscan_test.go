package beqflow

import (
	"errors"
	"testing"
	"time"
)

func resetAuto() {
	autoMu.Lock()
	autoDay, autoPending = "", false
	autoMu.Unlock()
}

func TestDailyScan(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, ny) }
	starts := 0
	start := func() error { starts++; return nil }
	idle := func() bool { return false }

	// runs once at 4:00, not again the same day
	resetAuto()
	for _, now := range []time.Time{at(15, 3, 59), at(15, 4, 0), at(15, 4, 1), at(15, 12, 0)} {
		autoScanTick(now, "04:00", idle, start)
	}
	if starts != 1 {
		t.Fatalf("starts on the day: %d, want 1", starts)
	}
	if n := nextAutoScan(at(15, 12, 0), "04:00"); !n.Equal(at(16, 4, 0)) {
		t.Fatalf("next after today's: %v", n)
	}
	autoScanTick(at(16, 4, 0), "04:00", idle, start)
	if starts != 2 {
		t.Fatalf("next day: %d starts, want 2", starts)
	}

	// something playing at 4:00: waits, then runs once playback stops (even past the hour)
	resetAuto()
	starts = 0
	playing := true
	play := func() bool { return playing }
	autoScanTick(at(17, 4, 0), "04:00", play, start)
	autoScanTick(at(17, 5, 30), "04:00", play, start)
	if starts != 0 {
		t.Fatal("scanned during playback")
	}
	if _, waiting := func() (int64, bool) { autoMu.Lock(); defer autoMu.Unlock(); return 0, autoPending }(); !waiting {
		t.Fatal("not marked as waiting")
	}
	playing = false
	autoScanTick(at(17, 5, 31), "04:00", play, start)
	autoScanTick(at(17, 5, 32), "04:00", play, start)
	if starts != 1 {
		t.Fatalf("after playback: %d starts, want 1", starts)
	}

	// GoWatchIt restarted at 9 pm: today's 4:00 is long gone, so tomorrow's
	resetAuto()
	starts = 0
	autoScanTick(at(18, 21, 0), "04:00", idle, start)
	if starts != 0 {
		t.Fatal("ran on a late restart")
	}
	if n := nextAutoScan(at(18, 21, 0), "04:00"); !n.Equal(at(19, 4, 0)) {
		t.Fatalf("next after a late restart: %v", n)
	}
	if n := nextAutoScan(at(18, 2, 0), "04:00"); !n.Equal(at(18, 4, 0)) {
		t.Fatalf("next before today's: %v", n)
	}

	// off
	resetAuto()
	for _, v := range []string{"off", "", "25:00", "4"} {
		autoScanTick(at(19, 4, 0), v, idle, start)
		if !nextAutoScan(at(19, 1, 0), v).IsZero() {
			t.Fatalf("%q should be off", v)
		}
	}
	if starts != 0 {
		t.Fatal("ran while off")
	}

	// a scan already running counts; another error is tried again next minute
	resetAuto()
	tries := 0
	autoScanTick(at(20, 4, 0), "04:00", idle, func() error { tries++; return errors.New("plex down") })
	autoScanTick(at(20, 4, 1), "04:00", idle, func() error { tries++; return ErrScanRunning })
	autoScanTick(at(20, 4, 2), "04:00", idle, func() error { tries++; return nil })
	if tries != 2 {
		t.Fatalf("tries %d, want 2 (failed, then a scan already running)", tries)
	}
}
