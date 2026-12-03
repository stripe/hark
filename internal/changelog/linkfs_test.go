package changelog

import (
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/spf13/afero"
)

// linkFs is a [afero.MemMapFs], which has no symbolic links, that reports the paths in
// links as links when lstat'd. Opening a link, or anything under a linked directory, fails
// with errFollowedLink, so a test can tell that hark never read through one.
type linkFs struct {
	afero.Fs
	links []string
}

var errFollowedLink = errors.New("followed a symbolic link")

// through reports whether opening name would follow one of the links.
func (l linkFs) through(name string) bool {
	return slices.ContainsFunc(l.links, func(link string) bool {
		return name == link || strings.HasPrefix(name, link+"/")
	})
}

func (l linkFs) Open(name string) (afero.File, error) {
	if l.through(name) {
		return nil, errFollowedLink
	}
	return l.Fs.Open(name)
}

func (l linkFs) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if l.through(name) {
		return nil, errFollowedLink
	}
	return l.Fs.OpenFile(name, flag, perm)
}

func (l linkFs) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	info, err := l.Stat(name)
	if err == nil && slices.Contains(l.links, name) {
		info = linkInfo{info}
	}
	return info, true, err
}

// linkInfo describes a symbolic link, wherever it points.
type linkInfo struct{ os.FileInfo }

func (linkInfo) Mode() os.FileMode { return os.ModeSymlink | 0o777 }
func (linkInfo) IsDir() bool       { return false }

// withLinks marks paths on fs as symbolic links.
func withLinks(fs afero.Fs, paths ...string) afero.Fs {
	return linkFs{Fs: fs, links: paths}
}
