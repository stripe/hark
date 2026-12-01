// Package regular reads and writes files only when they are regular files, never through
// a symbolic link.
//
// The files hark handles come from a repo's own tree, which a pull request can change, so
// following a link there would have hark read or write a file outside the repo.
package regular

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/spf13/afero"
)

// ReadFile reads the regular file at path, refusing a symbolic link or anything else that
// is not a regular file. A missing file is reported with an error that satisfies
// [os.IsNotExist].
func ReadFile(fsys afero.Fs, path string) ([]byte, error) {
	info, err := lstat(fsys, path)
	if err != nil {
		return nil, err
	}
	if err := Check(path, info); err != nil {
		return nil, err
	}
	return afero.ReadFile(fsys, path)
}

// WriteFile writes data to path, creating it if it is missing. An existing path has to be
// a regular file, so a symbolic link is refused rather than followed, even one that
// points nowhere yet.
func WriteFile(fsys afero.Fs, path string, data []byte, perm fs.FileMode) error {
	if err := File(fsys, path); err != nil {
		return err
	}
	return afero.WriteFile(fsys, path, data, perm)
}

// File errors if path exists and is not a regular file. A missing file is fine.
func File(fsys afero.Fs, path string) error {
	info, err := lstat(fsys, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	}
	return Check(path, info)
}

// Check errors unless info, as described by an lstat of path, is a regular file.
func Check(path string, info fs.FileInfo) error {
	switch mode := info.Mode(); {
	case mode&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a symbolic link; hark only reads and writes regular files", path)
	case !mode.IsRegular():
		return fmt.Errorf("%s is not a regular file", path)
	}
	return nil
}

// Dir errors if path is a symbolic link, since everything hark reads or writes inside it
// would be wherever the link points. A missing directory is fine.
func Dir(fsys afero.Fs, path string) error {
	info, err := lstat(fsys, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a symbolic link; hark does not follow links out of the repo", path)
	}
	return nil
}

// lstat describes path itself rather than what it links to, on filesystems that have
// links. One that doesn't, like [afero.MemMapFs], can't hold a link to follow.
func lstat(fsys afero.Fs, path string) (fs.FileInfo, error) {
	if l, ok := fsys.(afero.Lstater); ok {
		info, _, err := l.LstatIfPossible(path)
		return info, err
	}
	return fsys.Stat(path)
}
