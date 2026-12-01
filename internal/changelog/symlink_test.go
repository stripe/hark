package changelog

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stripe/hark/changefile"
	"github.com/stripe/hark/releases"
)

// These tests run against the real filesystem, since symbolic links are the point and
// the in-memory one has none.

// a released repo: one release, and a changefile shipped in it.
const (
	diskVersions   = `{` + gaMetadata + `"releases":[{"version":"2.3.4","released_on":"2026-01-15"}]}`
	diskChangefile = "2026-01-14_xavdid_add-widgets.change.md"
)

// outsideText is what a file outside the repo holds, so a test can tell whether hark
// read it or wrote over it.
const outsideText = "outside the repo\n"

// diskFixture is [buildFixture] on disk. It returns the filesystem, rooted at the repo,
// and the repo's real path, for laying links inside it.
func diskFixture(t *testing.T, changefiles map[string]string) (afero.Fs, string) {
	t.Helper()

	root := t.TempDir()
	fs := afero.NewBasePathFs(afero.NewOsFs(), root)
	seedFixture(t, fs, diskVersions, changefiles)
	return fs, root
}

// shippedRepo is a [diskFixture] holding one released change.
func shippedRepo(t *testing.T) (afero.Fs, string) {
	t.Helper()
	return diskFixture(t, map[string]string{diskChangefile: goodChangefileFor("2.3.4")})
}

func goodChangefileFor(version string) string {
	return "---\ntitle: \"Add widgets\"\nreleased_in_version: \"" + version + "\"\n---\n"
}

// outsideFile is a file in a directory of its own, away from any repo, holding [outsideText].
func outsideFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "elsewhere.md")
	require.NoError(t, os.WriteFile(path, []byte(outsideText), 0o644))
	return path
}

// symlink makes rel (relative to root) a symbolic link to target, creating its parent.
func symlink(t *testing.T, root, rel, target string) {
	t.Helper()

	path := filepath.Join(root, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.Symlink(target, path))
}

func runBuild(fs afero.Fs) error {
	return Build(context.Background(), Options{Fs: fs, Out: &bytes.Buffer{}})
}

func runRelease(fs afero.Fs, version string) (string, error) {
	var out bytes.Buffer
	err := Release(context.Background(), Options{
		Fs:  fs,
		Out: &out,
		Now: func() time.Time { return time.Date(2026, 9, 9, 12, 0, 0, 0, time.Local) },
	}, releases.Release{Version: version})
	return out.String(), err
}

// Linking is not a way around the file type: on disk, the ordinary layout still builds,
// releases, and seeds its guide.
func TestDisk_RegularFilesStillWork(t *testing.T) {
	fs, root := diskFixture(t, map[string]string{
		"2026-01-14_xavdid_add-widgets.change.md": goodChangefileFor("2.3.4"),
		"2026-09-08_xavdid_add-gadgets.change.md": pendingChangefile,
	})
	writeIntro(t, fs, "2.3.4", "Widgets have arrived.")

	out, err := runValidate(t, fs)
	require.NoError(t, err, out)

	_, err = runRelease(fs, "2.4.0")
	require.NoError(t, err)

	changelog, err := os.ReadFile(filepath.Join(root, changelogPath))
	require.NoError(t, err)
	assert.Contains(t, string(changelog), "Widgets have arrived.")
	assert.Contains(t, string(changelog), "2.4.0 - 2026-09-09")

	_, err = os.Stat(filepath.Join(root, guidePath(3)))
	require.NoError(t, err)

	// A rebuild overwrites the changelog it wrote.
	require.NoError(t, runBuild(fs))
}

func TestBuild_RefusesASymlinkedIntro(t *testing.T) {
	fs, root := shippedRepo(t)
	symlink(t, root, introsFixtureDir+"/intro-2.3.4.md", outsideFile(t))

	err := runBuild(fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), filepath.Join(introsFixtureDir, "intro-2.3.4.md"))
	assert.Contains(t, err.Error(), "symbolic link")

	assertNotInChangelog(t, root)
}

func TestValidate_RejectsASymlinkedIntro(t *testing.T) {
	fs, root := shippedRepo(t)
	symlink(t, root, introsFixtureDir+"/intro-2.3.4.md", outsideFile(t))

	out, err := runValidate(t, fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "intros are invalid")
	assert.Contains(t, out, filepath.Join(introsFixtureDir, "intro-2.3.4.md"))
	assert.Contains(t, out, "symbolic link")
}

// A link for the directory is as good as one for the file, so it is refused too.
func TestBuild_RefusesASymlinkedIntrosDirectory(t *testing.T) {
	fs, root := shippedRepo(t)
	elsewhere := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(elsewhere, "intro-2.3.4.md"), []byte(outsideText), 0o644))
	symlink(t, root, introsFixtureDir, elsewhere)

	err := runBuild(fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), introsFixtureDir)
	assert.Contains(t, err.Error(), "symbolic link")
	assertNotInChangelog(t, root)

	_, err = runValidate(t, fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), introsFixtureDir)
}

func TestBuild_RefusesASymlinkedChangefile(t *testing.T) {
	fs, root := diskFixture(t, nil)
	target := filepath.Join(t.TempDir(), "elsewhere.md")
	require.NoError(t, os.WriteFile(target, []byte(goodChangefileFor("2.3.4")), 0o644))
	symlink(t, root, changesFixtureDir+"/"+diskChangefile, target)

	err := runBuild(fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symbolic link")

	out, err := runValidate(t, fs)
	require.Error(t, err)
	assert.Contains(t, out, diskChangefile)
	assert.Contains(t, out, "symbolic link")
}

func TestBuild_RefusesASymlinkedReleasesFile(t *testing.T) {
	fs, root := shippedRepo(t)
	target := filepath.Join(t.TempDir(), "releases.json")
	require.NoError(t, os.WriteFile(target, []byte(diskVersions), 0o644))
	require.NoError(t, os.Remove(filepath.Join(root, versionsFixturePath)))
	symlink(t, root, versionsFixturePath, target)

	err := runBuild(fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symbolic link")
}

func TestBuild_DoesNotWriteThroughASymlinkedChangelog(t *testing.T) {
	fs, root := shippedRepo(t)
	target := outsideFile(t)
	symlink(t, root, changelogPath, target)

	err := runBuild(fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), changelogPath)
	assert.Contains(t, err.Error(), "symbolic link")

	assertUnchanged(t, target)
}

// A link that points nowhere yet would be created by the write, so it is refused as well.
func TestBuild_DoesNotWriteThroughADanglingChangelogLink(t *testing.T) {
	fs, root := shippedRepo(t)
	target := filepath.Join(t.TempDir(), "not-yet.md")
	symlink(t, root, changelogPath, target)

	require.Error(t, runBuild(fs))

	_, err := os.Lstat(target)
	assert.True(t, os.IsNotExist(err), "the link's target was created")
}

func TestValidate_RejectsASymlinkedChangelog(t *testing.T) {
	fs, root := shippedRepo(t)
	symlink(t, root, changelogPath, outsideFile(t))

	_, err := runValidate(t, fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), changelogPath)
	assert.Contains(t, err.Error(), "symbolic link")
}

func TestRelease_DoesNotWriteThroughASymlinkedMigrationGuide(t *testing.T) {
	fs, root := diskFixture(t, map[string]string{diskChangefile: pendingChangefile})
	target := filepath.Join(t.TempDir(), "not-yet.md")
	symlink(t, root, guidePath(3), target)

	_, err := runRelease(fs, "2.4.0")
	require.Error(t, err)

	_, err = os.Lstat(target)
	assert.True(t, os.IsNotExist(err), "the link's target was created")
}

func TestRelease_DoesNotWriteIntoASymlinkedMigrationGuidesDirectory(t *testing.T) {
	fs, root := diskFixture(t, map[string]string{diskChangefile: pendingChangefile})
	elsewhere := t.TempDir()
	symlink(t, root, HarkDir+"/"+MigrationGuidesDir, elsewhere)

	_, err := runRelease(fs, "2.4.0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), filepath.Join(HarkDir, MigrationGuidesDir))

	entries, err := os.ReadDir(elsewhere)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestValidate_RejectsASymlinkedMigrationGuide(t *testing.T) {
	fs, root := shippedRepo(t)
	symlink(t, root, guidePath(3), outsideFile(t))

	out, err := runValidate(t, fs)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration guides are invalid")
	assert.Contains(t, out, filepath.Join(HarkDir, MigrationGuidesDir, MigrationGuideName(3)))
	assert.Contains(t, out, "symbolic link")
}

func TestValidate_RejectsASymlinkedHarkDirectory(t *testing.T) {
	_, elsewhere := shippedRepo(t)
	root := t.TempDir()
	symlink(t, root, HarkDir, filepath.Join(elsewhere, HarkDir))

	_, err := runValidate(t, afero.NewBasePathFs(afero.NewOsFs(), root))
	require.Error(t, err)
	assert.Contains(t, err.Error(), HarkDir)
	assert.Contains(t, err.Error(), "symbolic link")
}

func TestNew_DoesNotWriteThroughASymlinkedChangefile(t *testing.T) {
	fs, root := diskFixture(t, nil)
	target := filepath.Join(t.TempDir(), "not-yet.md")
	symlink(t, root, changesFixtureDir+"/2026-09-09_xavdid_add-widgets.change.md", target)

	_, _, opts := newFixture(t)
	opts.Fs = fs
	_, err := newChange(t, opts, changefile.Changefile{Title: "Add widgets"}, NewOptions{Slug: "add-widgets"})
	require.Error(t, err)

	_, err = os.Lstat(target)
	assert.True(t, os.IsNotExist(err), "the link's target was created")
}

// assertNotInChangelog checks that nothing from outside the repo reached its changelog.
func assertNotInChangelog(t *testing.T, root string) {
	t.Helper()

	changelog, err := os.ReadFile(filepath.Join(root, changelogPath))
	if os.IsNotExist(err) {
		return
	}
	require.NoError(t, err)
	assert.NotContains(t, string(changelog), outsideText)
}

// assertUnchanged checks that a file outside the repo still holds [outsideText].
func assertUnchanged(t *testing.T, path string) {
	t.Helper()

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, outsideText, string(got))
}
