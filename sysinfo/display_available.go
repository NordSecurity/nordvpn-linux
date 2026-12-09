package sysinfo

import "os"

func isDisplayAvailable(readEnv envReader) bool {
	return readEnv("WAYLAND_DISPLAY") != "" || readEnv("DISPLAY") != ""
}

// IsDisplayAvailable checks whether a Wayland or X11 display is set in the environment
func IsDisplayAvailable() bool {
	return isDisplayAvailable(os.Getenv)
}
