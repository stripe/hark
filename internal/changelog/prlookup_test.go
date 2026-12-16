package changelog

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gitRepo is a real repository in a temp dir: gitFinder is a boundary with git itself,
// which an in-memory filesystem can't stand in for.
func gitRepo(t *testing.T) (dir string, git func(args ...string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	dir = t.TempDir()
	git = func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=hark", "GIT_AUTHOR_EMAIL=hark@example.com",
			"GIT_COMMITTER_NAME=hark", "GIT_COMMITTER_EMAIL=hark@example.com")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	// a commit with no parents never names a PR, so changefiles have to come after this one
	git("commit", "-q", "--allow-empty", "-m", "Initial commit")
	return dir, git
}

func writeChangefile(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, ".hark", "changes", name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(pendingChangefile), 0o644))
	return path
}

func TestGitFinder_ReadsSquashSubject(t *testing.T) {
	dir, git := gitRepo(t)
	path := writeChangefile(t, dir, "2026-09-08_xavdid_add-widgets.change.md")
	git("add", ".")
	git("commit", "-q", "-m", "Add widgets (#42)")

	// a later commit touching the file isn't the one that added it
	require.NoError(t, os.WriteFile(path, []byte(pendingChangefile+"more\n"), 0o644))
	git("commit", "-q", "-am", "Reword widgets (#43)")

	assert.Equal(t, "https://github.com/stripe/stripe-go/pull/42",
		gitLocator{}.SourcePR(context.Background(), "stripe/stripe-go", path))
}

func TestGitFinder_UncommittedFileHasNoPR(t *testing.T) {
	dir, git := gitRepo(t)
	writeChangefile(t, dir, "2026-09-08_xavdid_committed.change.md")
	git("add", ".")
	git("commit", "-q", "-m", "Initial (#1)")
	path := writeChangefile(t, dir, "2026-09-09_xavdid_add-widgets.change.md")

	assert.Empty(t, gitLocator{}.SourcePR(context.Background(), "stripe/stripe-go", path))
}

// A direct push, like a bulk rename, has no PR number to read.
func TestGitFinder_NonSquashCommitHasNoPR(t *testing.T) {
	dir, git := gitRepo(t)
	path := writeChangefile(t, dir, "2026-09-08_xavdid_add-widgets.change.md")
	git("add", ".")
	git("commit", "-q", "-m", "rename changefiles")

	assert.Empty(t, gitLocator{}.SourcePR(context.Background(), "stripe/stripe-go", path))
}

// A shallow clone's oldest commit looks like it added every file, so it can't be trusted.
func TestGitFinder_ShallowBoundaryHasNoPR(t *testing.T) {
	dir, git := gitRepo(t)
	writeChangefile(t, dir, "2026-09-08_xavdid_add-widgets.change.md")
	git("add", ".")
	git("commit", "-q", "-m", "Add widgets (#42)")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "other"), []byte("x"), 0o644))
	git("add", ".")
	git("commit", "-q", "-m", "Unrelated (#43)")

	shallow := filepath.Join(t.TempDir(), "shallow")
	git("clone", "-q", "--depth", "1", "file://"+dir, shallow)

	assert.Empty(t, gitLocator{}.SourcePR(context.Background(), "stripe/stripe-go",
		filepath.Join(shallow, ".hark", "changes", "2026-09-08_xavdid_add-widgets.change.md")))
}

func TestGitFinder_OutsideARepoHasNoPR(t *testing.T) {
	path := writeChangefile(t, t.TempDir(), "2026-09-08_xavdid_add-widgets.change.md")

	assert.Empty(t, gitLocator{}.SourcePR(context.Background(), "stripe/stripe-go", path))
}
