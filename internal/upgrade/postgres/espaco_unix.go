//go:build !windows

package postgres

import "golang.org/x/sys/unix"

func livre(pasta string) (int64, error) {
	var info unix.Statfs_t
	erro := unix.Statfs(pasta, &info)
	return int64(info.Bavail) * int64(info.Bsize), erro
}
