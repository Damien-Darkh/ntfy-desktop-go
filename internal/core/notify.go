package core

import (
	"time"

	"github.com/Damien-Darkh/ntfy-desktop-go/internal/config"
	"github.com/Damien-Darkh/ntfy-desktop-go/internal/store"
)

// UrgentPriority is ntfy's highest priority level ("max").
const UrgentPriority = 5

// ShouldNotify decides whether a new message gets a desktop notification.
// Messages are always stored and shown in the history either way.
//
//   - Urgent messages (priority 5) always notify, even in Do Not Disturb or
//     during quiet hours.
//   - Everything else is silenced by Do Not Disturb (including a timed pause
//     that has not ended yet) and by active quiet hours.
func ShouldNotify(m store.Message, cfg config.Config, now time.Time) bool {
	if m.Priority >= UrgentPriority {
		return true
	}
	if cfg.DNDActive(now) {
		return false
	}
	return !cfg.QuietHours.Active(now)
}
