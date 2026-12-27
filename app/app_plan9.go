package app

import (
	"net/url"
	"os/exec"
	"time"

	"fyne.io/fyne/v2"
)

// OpenURL hands the address to the plumber, which knows the program for it.
func (*fyneApp) OpenURL(u *url.URL) error {
	return exec.Command("plumb", u.String()).Run() //gosec:disable G204 -- It’s the callers responsibility to validate the input.
}

func (*fyneApp) SendNotification(*fyne.Notification) {
	fyne.LogError("Refusing to show notification: Plan 9 has none", nil)
}

func (a *fyneApp) ScheduleNotification(n *fyne.Notification, when time.Time) (*fyne.ScheduledNotification, error) {
	return a.scheduleViaScheduler(n, when)
}

func (a *fyneApp) CancelScheduledNotification(id string) error {
	return a.cancelViaScheduler(id)
}

func watchTheme(*settings) {}

func (*fyneApp) registerRepositories() {}
