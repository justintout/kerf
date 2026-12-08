package ui

import "github.com/justintout/kerf/internal/platform"

// openExternalURL delegates to platform.OpenInSystem.
func openExternalURL(u string) {
	platform.OpenInSystem(u)
}
