package cli

import "syscall"

// onMemory says whether a folder's files are kept in memory.
func onMemory(path string) bool {
	const tmpfs, ramfs = 0x01021994, 0x858458f6
	var fs syscall.Statfs_t
	if syscall.Statfs(path, &fs) != nil {
		return false
	}
	return fs.Type == tmpfs || fs.Type == ramfs
}
