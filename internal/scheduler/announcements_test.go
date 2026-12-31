package scheduler

import (
	"testing"
	"time"

	"jukem/internal/store"
)

func ptrS(s string) *string { return &s }
func ptrI(i int) *int       { return &i }

func at(loc *time.Location, day int, hh, mm int) time.Time {
	return time.Date(2026, 9, day, hh, mm, 0, 0, loc)
}

// Monday 2026-09-14, Tuesday 2026-09-15.
func TestAnnouncementDueAtTime(t *testing.T) {
	loc := time.UTC
	a := store.Announcement{Enabled: true, Days: store.Monday, Mode: "at", AtTime: ptrS("10:15")}

	if _, ok := AnnouncementDue(a, at(loc, 14, 10, 14), loc); ok {
		t.Fatal("before its time")
	}
	slot, ok := AnnouncementDue(a, at(loc, 14, 10, 15), loc)
	if !ok || slot != at(loc, 14, 10, 15) {
		t.Fatalf("at its time: %v %v", slot, ok)
	}
	if _, ok := AnnouncementDue(a, at(loc, 14, 10, 18), loc); ok {
		t.Fatal("later than the grace")
	}
	if _, ok := AnnouncementDue(a, at(loc, 15, 10, 15), loc); ok {
		t.Fatal("another day")
	}
	played := at(loc, 14, 10, 15)
	a.LastPlayed = &played
	if _, ok := AnnouncementDue(a, at(loc, 14, 10, 16), loc); ok {
		t.Fatal("played for this time already")
	}
}

func TestAnnouncementDueEvery(t *testing.T) {
	loc := time.UTC
	a := store.Announcement{Enabled: true, Days: store.AllDays, Mode: "every",
		StartTime: ptrS("09:00"), EndTime: ptrS("10:00"), EveryMinutes: ptrI(20)}

	for _, tc := range []struct {
		hh, mm int
		want   bool
	}{
		{8, 59, false},
		{9, 0, true},
		{9, 1, true},    // inside the grace of the 09:00 slot
		{9, 5, false},   // past the grace, before the next slot
		{9, 20, true},   // second slot
		{9, 40, true},   // third slot
		{10, 0, true},   // the last slot is the end itself
		{10, 20, false}, // after the end
	} {
		_, ok := AnnouncementDue(a, at(loc, 14, tc.hh, tc.mm), loc)
		if ok != tc.want {
			t.Errorf("%02d:%02d: due %v, want %v", tc.hh, tc.mm, ok, tc.want)
		}
	}
}

func TestAnnouncementDueDisabledOrIncomplete(t *testing.T) {
	loc := time.UTC
	off := store.Announcement{Enabled: false, Days: store.AllDays, Mode: "at", AtTime: ptrS("10:15")}
	if _, ok := AnnouncementDue(off, at(loc, 14, 10, 15), loc); ok {
		t.Fatal("an announcement that is off never plays")
	}
	noTime := store.Announcement{Enabled: true, Days: store.AllDays, Mode: "at"}
	if _, ok := AnnouncementDue(noTime, at(loc, 14, 10, 15), loc); ok {
		t.Fatal("no time, no play")
	}
	halfWindow := store.Announcement{Enabled: true, Days: store.AllDays, Mode: "every",
		StartTime: ptrS("10:00"), EveryMinutes: ptrI(15)}
	if _, ok := AnnouncementDue(halfWindow, at(loc, 14, 10, 0), loc); ok {
		t.Fatal("a start without an end is no window")
	}
}

// Hours can end at midnight or after it, and an interval can have no hours.
// The days are the days on which the hours start.
func TestAnnouncementHours(t *testing.T) {
	loc := time.UTC
	hours := func(days int, start, end string, every int) store.Announcement {
		a := store.Announcement{Enabled: true, Days: days, Mode: "every", EveryMinutes: ptrI(every)}
		if start != "" {
			a.StartTime, a.EndTime = ptrS(start), ptrS(end)
		}
		return a
	}
	noon := hours(store.Monday, "12:00", "00:00", 60)
	late := hours(store.Monday, "20:00", "02:00", 45)
	allDay := hours(store.Monday, "", "", 15)
	odd := hours(store.AllDays, "", "", 7)
	closing := store.Announcement{Enabled: true, Days: store.Monday, Mode: "at", AtTime: ptrS("23:59")}

	for _, tc := range []struct {
		name string
		a    store.Announcement
		now  time.Time
		due  time.Time // zero: not due
		next time.Time
	}{
		{"noon, before", noon, at(loc, 14, 11, 59), time.Time{}, at(loc, 14, 12, 0)},
		{"noon, first", noon, at(loc, 14, 12, 0), at(loc, 14, 12, 0), at(loc, 14, 13, 0)},
		{"noon, 11 PM", noon, at(loc, 14, 23, 0), at(loc, 14, 23, 0), at(loc, 15, 0, 0)},
		{"noon, midnight", noon, at(loc, 15, 0, 0), at(loc, 15, 0, 0), at(loc, 21, 12, 0)},
		{"noon, midnight before its day", noon, at(loc, 14, 0, 0), time.Time{}, at(loc, 14, 12, 0)},
		{"noon, after midnight", noon, at(loc, 15, 1, 0), time.Time{}, at(loc, 21, 12, 0)},
		{"late, across midnight", late, at(loc, 15, 0, 30), at(loc, 15, 0, 30), at(loc, 15, 1, 15)},
		{"late, the end", late, at(loc, 15, 2, 0), at(loc, 15, 2, 0), at(loc, 21, 20, 0)},
		{"all day, first", allDay, at(loc, 14, 0, 0), at(loc, 14, 0, 0), at(loc, 14, 0, 15)},
		{"all day, 3:15", allDay, at(loc, 14, 3, 15), at(loc, 14, 3, 15), at(loc, 14, 3, 30)},
		{"all day, the last", allDay, at(loc, 14, 23, 45), at(loc, 14, 23, 45), at(loc, 21, 0, 0)},
		{"all day, the next midnight", allDay, at(loc, 15, 0, 0), time.Time{}, at(loc, 21, 0, 0)},
		// 23:55 is the last multiple of 7 minutes, and midnight starts again.
		{"odd, the last", odd, at(loc, 14, 23, 55), at(loc, 14, 23, 55), at(loc, 15, 0, 0)},
		// The grace of a play before midnight reaches into the next day.
		{"closing, after midnight", closing, at(loc, 15, 0, 1), at(loc, 14, 23, 59), at(loc, 21, 23, 59)},
	} {
		due, ok := AnnouncementDue(tc.a, tc.now, loc)
		if ok == tc.due.IsZero() || !due.Equal(tc.due) {
			t.Errorf("%s: due %v %v, want %v", tc.name, due, ok, tc.due)
		}
		if next, ok := nextSlot(tc.a, tc.now, loc); !ok || !next.Equal(tc.next) {
			t.Errorf("%s: next %v %v, want %v", tc.name, next, ok, tc.next)
		}
	}
}

// A zone with daylight saving must not repeat or skip a play.
func TestAnnouncementDueZone(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no zone database")
	}
	a := store.Announcement{Enabled: true, Days: store.AllDays, Mode: "at", AtTime: ptrS("10:15")}
	utc := time.Date(2026, 9, 14, 14, 15, 0, 0, time.UTC) // 10:15 in New York
	if _, ok := AnnouncementDue(a, utc, loc); !ok {
		t.Fatal("due in the configured zone")
	}
	if _, ok := AnnouncementDue(a, utc, time.UTC); ok {
		t.Fatal("not due in UTC")
	}
}

func TestNextAnnouncements(t *testing.T) {
	loc := time.UTC
	every := store.Announcement{ID: 1, Name: "Offer", Enabled: true, Days: store.AllDays, Mode: "every",
		StartTime: ptrS("09:00"), EndTime: ptrS("10:00"), EveryMinutes: ptrI(20)}
	closing := store.Announcement{ID: 2, Name: "Closing", Enabled: true, Days: store.Monday, Mode: "at", AtTime: ptrS("09:40")}
	off := store.Announcement{ID: 3, Name: "Off", Enabled: false, Days: store.AllDays, Mode: "at", AtTime: ptrS("09:05")}
	list := []store.Announcement{every, closing, off}

	for _, tc := range []struct {
		now   time.Time
		want  time.Time
		names string
	}{
		{at(loc, 14, 8, 0), at(loc, 14, 9, 0), "Offer"},
		// A slot that is due now, and did not play yet, is the next one.
		{at(loc, 14, 9, 0), at(loc, 14, 9, 0), "Offer"},
		{at(loc, 14, 9, 1), at(loc, 14, 9, 0), "Offer"},
		{at(loc, 14, 9, 21), at(loc, 14, 9, 20), "Offer"}, // still inside the grace
		{at(loc, 14, 9, 23), at(loc, 14, 9, 40), "Offer,Closing"},
		{at(loc, 14, 10, 0), at(loc, 14, 10, 0), "Offer"}, // the last slot is due now
		{at(loc, 14, 10, 3), at(loc, 15, 9, 0), "Offer"},  // tomorrow
	} {
		got, group, ok := NextAnnouncements(list, tc.now, loc)
		names := ""
		for i, a := range group {
			if i > 0 {
				names += ","
			}
			names += a.Name
		}
		if !ok || !got.Equal(tc.want) || names != tc.names {
			t.Errorf("at %v: %v %q %v, want %v %q", tc.now, got, names, ok, tc.want, tc.names)
		}
	}

	// Closing plays on Mondays only, so from Tuesday the next one is six
	// days later.
	got, _, ok := NextAnnouncements([]store.Announcement{closing}, at(loc, 15, 12, 0), loc)
	if !ok || !got.Equal(at(loc, 21, 9, 40)) {
		t.Fatalf("next Monday: %v %v", got, ok)
	}
	if _, _, ok := NextAnnouncements([]store.Announcement{off}, at(loc, 14, 8, 0), loc); ok {
		t.Fatal("an announcement that is off has no next time")
	}
}
