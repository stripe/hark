package regular

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These run on the real filesystem, since the in-memory one has no symbolic links.

const original = "original\n"

// disk is a directory holding a regular file, a link to it, a link to nowhere, and a
// subdirectory, along with a filesystem to reach them through.
func disk(t *testing.T) (afero.Fs, string) {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.md"), []byte(original), 0o644))
	require.NoError(t, os.Symlink(filepath.Join(dir, "file.md"), filepath.Join(dir, "link.md")))
	require.NoError(t, os.Symlink(filepath.Join(dir, "nowhere.md"), filepath.Join(dir, "dangling.md")))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(dir, "sub"), filepath.Join(dir, "linked-sub")))
	return afero.NewOsFs(), dir
}

func TestReadFile(t *testing.T) {
	fs, dir := disk(t)

	got, err := ReadFile(fs, filepath.Join(dir, "file.md"))
	require.NoError(t, err)
	assert.Equal(t, original, string(got))

	_, err = ReadFile(fs, filepath.Join(dir, "link.md"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), filepath.Join(dir, "link.md"))
	assert.Contains(t, err.Error(), "symbolic link")

	_, err = ReadFile(fs, filepath.Join(dir, "sub"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a regular file")

	// Callers tell a missing file apart from a broken one.
	_, err = ReadFile(fs, filepath.Join(dir, "missing.md"))
	assert.True(t, os.IsNotExist(err), "got %v", err)
}

func TestWriteFile(t *testing.T) {
	fs, dir := disk(t)

	require.NoError(t, WriteFile(fs, filepath.Join(dir, "file.md"), []byte("new\n"), 0o644))
	got, err := os.ReadFile(filepath.Join(dir, "file.md"))
	require.NoError(t, err)
	assert.Equal(t, "new\n", string(got))

	require.NoError(t, WriteFile(fs, filepath.Join(dir, "created.md"), []byte("new\n"), 0o644))
	_, err = os.Stat(filepath.Join(dir, "created.md"))
	require.NoError(t, err)

	err = WriteFile(fs, filepath.Join(dir, "sub"), []byte("new\n"), 0o644)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a regular file")
}

func TestWriteFile_RefusesALink(t *testing.T) {
	fs, dir := disk(t)

	err := WriteFile(fs, filepath.Join(dir, "link.md"), []byte("new\n"), 0o644)
	require.Error(t, err)
	assert.Contains(t, err.Error(), filepath.Join(dir, "link.md"))
	assert.Contains(t, err.Error(), "symbolic link")

	got, err := os.ReadFile(filepath.Join(dir, "file.md"))
	require.NoError(t, err)
	assert.Equal(t, original, string(got))

	// writing through a link to nowhere would create its target
	require.Error(t, WriteFile(fs, filepath.Join(dir, "dangling.md"), []byte("new\n"), 0o644))
	_, err = os.Lstat(filepath.Join(dir, "nowhere.md"))
	assert.True(t, os.IsNotExist(err), "the link's target was created")
}

func TestDir(t *testing.T) {
	fs, dir := disk(t)

	require.NoError(t, Dir(fs, filepath.Join(dir, "sub")))
	require.NoError(t, Dir(fs, filepath.Join(dir, "missing")))

	err := Dir(fs, filepath.Join(dir, "linked-sub"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), filepath.Join(dir, "linked-sub"))
	assert.Contains(t, err.Error(), "symbolic link")
}

// The in-memory filesystem the rest of hark's tests use behaves the same for regular files.
func TestMemMapFs(t *testing.T) {
	fs := afero.NewMemMapFs()

	require.NoError(t, WriteFile(fs, "/a.md", []byte(original), 0o644))
	got, err := ReadFile(fs, "/a.md")
	require.NoError(t, err)
	assert.Equal(t, original, string(got))

	_, err = ReadFile(fs, "/missing.md")
	assert.True(t, os.IsNotExist(err), "got %v", err)
}
