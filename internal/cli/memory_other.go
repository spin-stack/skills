//go:build !linux

package cli

// onMemory says whether a folder's files are kept in memory. Only Linux mounts /tmp that way.
func onMemory(string) bool { return false }
