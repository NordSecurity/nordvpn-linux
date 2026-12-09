package sysinfo

import "os"

func isSSHSession(readEnv envReader) bool {
	return readEnv("SSH_CONNECTION") != ""
}

// IsSSHSession checks whether the process was started from an SSH session
func IsSSHSession() bool {
	return isSSHSession(os.Getenv)
}
