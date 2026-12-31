package scheduler

import (
	"time"

	"jukem/internal/store"
)

// AnnouncementGrace is how late an announcement may still play. A machine
// that was off, or busy, does not play an old announcement when it returns.
const AnnouncementGrace = 2 * time.Minute

// AnnouncementDue reports the time an announcement should play for, when it
// is due now. It is due when its time has passed by less than the grace, and
// it has not played for that time yet.
func AnnouncementDue(a store.Announcement, now time.Time, loc *time.Location) (time.Time, bool) {
	if !a.Enabled {
		return time.Time{}, false
	}
	slot, ok := lastSlot(a, now.In(loc), loc)
	if !ok || now.Sub(slot) > AnnouncementGrace {
		return time.Time{}, false
	}
	if a.LastPlayed != nil && !a.LastPlayed.Before(slot) {
		return time.Time{}, false
	}
	return slot, true
}

// lastSlot returns the newest play time that is not after local. The hours
// of the day before can reach past midnight, so it looks at two days.
func lastSlot(a store.Announcement, local time.Time, loc *time.Location) (time.Time, bool) {
	for d := range 2 {
		day := time.Date(local.Year(), local.Month(), local.Day()-d, 0, 0, 0, 0, loc)
		first, last, step, ok := playTimes(a, day)
		if !ok || local.Before(first) {
			continue
		}
		if local.Before(last) {
			last = local
		}
		return first.Add(last.Sub(first) / step * step), true
	}
	return time.Time{}, false
}

// playTimes returns the play times that belong to a local day: first,
// first+step, ... and none after last. The day is the one on which the hours
// start. ok is false when the announcement does not play on that day.
func playTimes(a store.Announcement, day time.Time) (first, last time.Time, step time.Duration, ok bool) {
	if a.Days&weekdayBit(day.Weekday()) == 0 {
		return first, last, 0, false
	}
	switch a.Mode {
	case "at":
		if a.AtTime == nil {
			return first, last, 0, false
		}
		first, ok = atTime(day, *a.AtTime)
		return first, first, time.Minute, ok
	case "every":
		if a.EveryMinutes == nil || *a.EveryMinutes <= 0 {
			return first, last, 0, false
		}
		step = time.Duration(*a.EveryMinutes) * time.Minute
		next := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, day.Location())
		if a.StartTime == nil && a.EndTime == nil {
			// No hours: the whole day. The next midnight belongs to the next day.
			return day, next.Add(-time.Nanosecond), step, true
		}
		if a.StartTime == nil || a.EndTime == nil {
			return first, last, 0, false
		}
		first, ok1 := atTime(day, *a.StartTime)
		last, ok2 := atTime(day, *a.EndTime)
		if *a.EndTime <= *a.StartTime {
			last, ok2 = atTime(next, *a.EndTime)
		}
		return first, last, step, ok1 && ok2 && !last.Before(first)
	}
	return first, last, 0, false
}

// atTime puts an HH:MM wall-clock time on a local day.
func atTime(day time.Time, hhmm string) (time.Time, bool) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, day.Location()), true
}

// NextAnnouncements returns the next play time after now, in the coming
// week, and the announcements that play at that time. ok is false when no
// announcement plays in the coming week.
func NextAnnouncements(list []store.Announcement, now time.Time, loc *time.Location) (time.Time, []store.Announcement, bool) {
	var first time.Time
	var group []store.Announcement
	for _, a := range list {
		// A time that is due now, and did not play yet, comes first. It
		// plays on one of the next checks.
		t, ok := AnnouncementDue(a, now, loc)
		if !ok {
			t, ok = nextSlot(a, now, loc)
		}
		switch {
		case !ok:
		case group == nil || t.Before(first):
			first, group = t, []store.Announcement{a}
		case t.Equal(first):
			group = append(group, a)
		}
	}
	return first, group, group != nil
}

// nextSlot returns the first play time of an announcement after now. It
// looks at the day before, whose hours can reach past midnight, at today and
// at the seven days after it.
func nextSlot(a store.Announcement, now time.Time, loc *time.Location) (time.Time, bool) {
	if !a.Enabled {
		return time.Time{}, false
	}
	local := now.In(loc)
	for d := -1; d <= 7; d++ {
		day := time.Date(local.Year(), local.Month(), local.Day()+d, 0, 0, 0, 0, loc)
		slot, last, step, ok := playTimes(a, day)
		if !ok {
			continue
		}
		if !slot.After(now) {
			slot = slot.Add((now.Sub(slot)/step + 1) * step)
		}
		if !slot.After(last) {
			return slot, true
		}
	}
	return time.Time{}, false
}
