//go:build !darwin

package platform

// InstallNativeMenu is a no-op on Linux and Windows, where kerf renders a
// tight theme-matched menu popover directly inside the 32dp top bar.
func InstallNativeMenu(_ []string, _ MenuHandler) {}
