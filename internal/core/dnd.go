package core

import "time"

// NextTime returns the next moment at hour:minute local time that is strictly
// after now: later today if that time has not passed yet, otherwise tomorrow.
// It is used for "Pause until tomorrow (07:00)".
func NextTime(now time.Time, hour, minute int) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}
