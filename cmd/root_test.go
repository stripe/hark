package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// run executes a fresh command tree with the given args and returns everything
// it wrote to stdout/stderr. Use it only for commands that never touch disk.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runFs(t, nil, args...)
}

// runFs is run bound to a specific filesystem, for commands that read or write
// files. A nil fs means the real one.
func runFs(t *testing.T, fs afero.Fs, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer
	root := newRootCmd("1.2.3", fs)
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)

	err := root.Execute()
	return out.String(), err
}

func runFsStreams(t *testing.T, fs afero.Fs, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return runFsInput(t, fs, strings.NewReader(""), args...)
}

func runFsInput(t *testing.T, fs afero.Fs, in io.Reader, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var out, errOut bytes.Buffer
	root := newRootCmd("1.2.3", fs)
	root.SetIn(in)
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)

	err = root.Execute()
	return out.String(), errOut.String(), err
}

// harkFs is a filesystem laid out the way hark expects, holding a releases file
// and one released changefile.
//
// Every test that runs a command body needs one of these: the operations all read
// the repo, so running them against the real filesystem would read (and write) the
// hark checkout itself.
func harkFs(t *testing.T) afero.Fs {
	t.Helper()

	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, ".hark/releases.json",
		[]byte(`{"metadata":{"language":"go","channel":"ga"},`+
			`"releases":[{"version":"1.0.0","released_on":"2024-01-15"}]}`), 0o644))
	require.NoError(t, afero.WriteFile(fs, ".hark/changes/2024-01-14_xavdid_did-thing.change.md",
		[]byte("---\ntitle: \"Did a thing\"\nreleased_in_version: \"1.0.0\"\n---\n"), 0o644))
	return fs
}

func TestVersionFlag(t *testing.T) {
	out, err := run(t, "--version")
	require.NoError(t, err)
	assert.Contains(t, out, "1.2.3")
}

func TestHelpListsAllCommands(t *testing.T) {
	out, err := run(t, "--help")
	require.NoError(t, err)

	for _, name := range []string{"new", "release", "build", "validate", "inspect", "changes"} {
		assert.Contains(t, out, name)
	}
}

func TestInspect(t *testing.T) {
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, "first.change.md", []byte("---\ntitle: First\nsemver_level: major\n---\n"), 0o644))
	require.NoError(t, afero.WriteFile(fs, "second.change.md", []byte("---\ntitle: Second\n---\n"), 0o644))

	stdout, stderr, err := runFsStreams(t, fs, "inspect", "second.change.md", "first.change.md")
	require.NoError(t, err)
	assert.Empty(t, stderr)

	var got []struct {
		Path        string `json:"path"`
		SemverLevel string `json:"semver_level"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Equal(t, []struct {
		Path        string `json:"path"`
		SemverLevel string `json:"semver_level"`
	}{
		{Path: "second.change.md", SemverLevel: "patch"},
		{Path: "first.change.md", SemverLevel: "major"},
	}, got)
}

func TestInspectReadsPathsFromStdin(t *testing.T) {
	fs := afero.NewMemMapFs()
	for _, path := range []string{"first file.change.md", "[draft].change.md"} {
		require.NoError(t, afero.WriteFile(fs, path, []byte("---\ntitle: A change\n---\n"), 0o644))
	}

	input := " \n" + `["first file.change.md","[draft].change.md"]`
	stdout, stderr, err := runFsInput(t, fs, strings.NewReader(input), "inspect")
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.JSONEq(t, `[{"path":"first file.change.md","semver_level":"patch"},{"path":"[draft].change.md","semver_level":"patch"}]`, stdout)

	stdout, _, err = runFsInput(t, fs, strings.NewReader("["), "inspect", "first file.change.md")
	require.NoError(t, err)
	assert.JSONEq(t, `[{"path":"first file.change.md","semver_level":"patch"}]`, stdout)
}

func TestInspectEmptyPathList(t *testing.T) {
	stdout, stderr, err := runFsInput(t, afero.NewMemMapFs(), strings.NewReader("[]\n"), "inspect")
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, "[]\n", stdout)
}

func TestInspectBump(t *testing.T) {
	fs := afero.NewMemMapFs()
	for file, fields := range map[string]string{
		"feature.change.md":  "semver_level: minor\n",
		"fix.change.md":      "",
		"breaking.change.md": "semver_level: major\n",
	} {
		require.NoError(t, afero.WriteFile(fs, file, []byte("---\ntitle: A change\n"+fields+"---\n"), 0o644))
	}
	for input, want := range map[string]string{
		`[]`:                "",
		`["fix.change.md"]`: "patch\n",
		`["feature.change.md","breaking.change.md","fix.change.md"]`: "major\n",
	} {
		out, _, err := runFsInput(t, fs, strings.NewReader(input), "inspect", "--show-next-version")
		require.NoError(t, err)
		assert.Equal(t, want, out)
	}
}

func TestInspectRejectsInvalidJSONOnStdin(t *testing.T) {
	for _, input := range []string{"", "file.change.md\n", `null`, `["file"`, `[1]`, `[null]`, `[""]`, `[] []`} {
		t.Run(input, func(t *testing.T) {
			stdout, stderr, err := runFsInput(t, afero.NewMemMapFs(), strings.NewReader(input), "inspect")
			require.Error(t, err)
			assert.Contains(t, stderr, "JSON array of ")
			assert.Empty(t, stdout)
		})
	}
}

func TestChangesSelectsAndComposesWithInspect(t *testing.T) {
	fs := harkFs(t)
	first := ".hark/changes/2024-01-16_bot_first.change.md"
	second := ".hark/changes/2024-01-16_bot_first/2024-01-17_bot_second.change.md"
	for _, path := range []string{second, first, "packages/example/.hark/changes/other.change.md"} {
		require.NoError(t, afero.WriteFile(fs, path, []byte("---\ntitle: New feature\nsemver_level: minor\n---\n"), 0o644))
	}
	stdout, stderr, err := runFsStreams(t, fs, "changes", "--unreleased")
	require.NoError(t, err)
	assert.Empty(t, stderr)
	var paths []string
	require.NoError(t, json.Unmarshal([]byte(stdout), &paths))
	require.Equal(t, []string{first, second}, paths)
	next, _, err := runFsInput(t, fs, strings.NewReader(stdout), "inspect", "--show-next-version")
	require.NoError(t, err)
	assert.Equal(t, "minor\n", next)
	stdout, _, err = runFsInput(t, fs, strings.NewReader(stdout), "inspect")
	require.NoError(t, err)
	assert.Contains(t, stdout, `"semver_level":"minor"`)

	stdout, _, err = runFsStreams(t, fs, "changes", "--release", "1.0.0")
	require.NoError(t, err)
	assert.JSONEq(t, `[".hark/changes/2024-01-14_xavdid_did-thing.change.md"]`, stdout)
}

func TestChangesEmptyAndInvalid(t *testing.T) {
	fs := harkFs(t)
	require.NoError(t, fs.RemoveAll(".hark/changes"))
	for _, args := range [][]string{{"--unreleased"}, {"--release", "1.0.0"}} {
		stdout, _, err := runFsStreams(t, fs, append([]string{"changes"}, args...)...)
		require.NoError(t, err)
		assert.Equal(t, "[]\n", stdout)
	}
	for _, args := range [][]string{nil, {"--release", "1.2.3"}, {"--unreleased", "--release", "1.0.0"}} {
		stdout, _, err := runFsStreams(t, fs, append([]string{"changes"}, args...)...)
		require.Error(t, err)
		assert.Empty(t, stdout)
	}
	require.NoError(t, afero.WriteFile(fs, ".hark/changes/bad.change.md", []byte("malformed"), 0o644))
	stdout, stderr, err := runFsStreams(t, fs, "changes", "--unreleased")
	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "bad.change.md")
}

func TestInspectFailureWritesNoJSONAndNamesPath(t *testing.T) {
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, "valid.change.md", []byte("---\ntitle: Valid\n---\n"), 0o644))

	stdout, stderr, err := runFsStreams(t, fs, "inspect", "valid.change.md", "missing.change.md")
	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "missing.change.md")
}

func TestUnknownCommand(t *testing.T) {
	_, err := run(t, "nope")
	require.Error(t, err)
}

// There are deliberately no flags for paths, so that the changelog and the
// changefiles cannot be pointed at different places. An intro is likewise a file
// the captain writes, not a flag.
func TestRejectedFlags(t *testing.T) {
	for _, args := range [][]string{
		{"build", "--dir", "changes"},
		{"build", "--versions-path", "meta/releases.json"},
		{"validate", "--dir", "changes"},
		{"release", "1.1.0", "--intro", "Some prose."},
	} {
		_, err := runFs(t, harkFs(t), args...)
		require.Error(t, err, "%v should not be accepted", args)
	}
}

// An intro is picked up from its file, with nothing on the command line naming it.
func TestReleaseUsesAnIntroFile(t *testing.T) {
	fs := harkFs(t)
	require.NoError(t, afero.WriteFile(fs, ".hark/intros/intro-1.1.0.md",
		[]byte("A big release.\n"), 0o644))

	out, err := runFs(t, fs, "release", "1.1.0")
	require.NoError(t, err)
	assert.Contains(t, out, "using intro .hark/intros/intro-1.1.0.md")

	changelog, err := afero.ReadFile(fs, "CHANGELOG.md")
	require.NoError(t, err)
	assert.Contains(t, string(changelog), "A big release.")
}

func TestBuild(t *testing.T) {
	fs := harkFs(t)

	out, err := runFs(t, fs, "build")
	require.NoError(t, err)
	assert.Contains(t, out, "CHANGELOG.md")

	written, err := afero.ReadFile(fs, "CHANGELOG.md")
	require.NoError(t, err)
	assert.Contains(t, string(written), "Did a thing")
}

// The releases file gives releases their order and dates, so build cannot run
// without one.
func TestBuildRequiresVersionsFile(t *testing.T) {
	_, err := runFs(t, afero.NewMemMapFs(), "build")
	require.Error(t, err)
}

func TestBuildRejectsArgs(t *testing.T) {
	_, err := run(t, "build", "docs/CHANGELOG.md")
	require.Error(t, err)
}

func TestValidate(t *testing.T) {
	out, err := runFs(t, harkFs(t), "validate")
	require.NoError(t, err)
	assert.Contains(t, out, "validated 1 changefiles")
}

// validate checks everything, so there is nothing to name.
func TestValidateRejectsArgs(t *testing.T) {
	_, err := run(t, "validate", "a.change.md")
	require.Error(t, err)
}

func TestValidateReportsAProblem(t *testing.T) {
	fs := harkFs(t)
	require.NoError(t, afero.WriteFile(fs, ".hark/changes/2024-01-15_xavdid_broken.change.md",
		[]byte("---\nsection: \"Added\"\n---\n"), 0o644))

	out, err := runFs(t, fs, "validate")
	require.Error(t, err)
	assert.Contains(t, out, "title is required")
}

func TestRelease(t *testing.T) {
	fs := harkFs(t)
	require.NoError(t, afero.WriteFile(fs, ".hark/changes/2024-02-01_xavdid_pending.change.md",
		[]byte("---\ntitle: \"Not shipped yet\"\n---\n"), 0o644))

	out, err := runFs(t, fs, "release", "1.1.0",
		"--pinned-api-version", "2024-01-01", "--minimum-runtime-version", "3.10")
	require.NoError(t, err)
	assert.Contains(t, out, "released 1.1.0")

	// The command looks PRs up in the real git history, which a changefile that only exists
	// in memory isn't part of, so this one can't pick up a PR from whatever repo runs the tests.
	pending, err := afero.ReadFile(fs, ".hark/changes/2024-02-01_xavdid_pending.change.md")
	require.NoError(t, err)
	assert.NotContains(t, string(pending), "pr_url")

	versions, err := afero.ReadFile(fs, ".hark/releases.json")
	require.NoError(t, err)
	assert.Contains(t, string(versions), "2024-01-01")
	assert.Contains(t, string(versions), "3.10")
}

func TestReleaseRequiresVersion(t *testing.T) {
	out, err := run(t, "release")
	require.Error(t, err)

	// A bad invocation should still show the user how to invoke it.
	assert.Contains(t, out, "Usage:")
}

func TestNew(t *testing.T) {
	fs := harkFs(t)

	out, err := runFs(t, fs, "new", "add-widgets",
		"--title", "Add support for widgets", "--pr-url", "https://github.com/stripe/stripe-go/pull/1",
		"--section", "Added", "--semver-level", "major", "--jira-tag", "DEVSDK-1", "--jira-tag", "DEVSDK-2")
	require.NoError(t, err)
	assert.Contains(t, out, "add-widgets.change.md")

	paths, err := afero.Glob(fs, ".hark/changes/*_add-widgets.change.md")
	require.NoError(t, err)
	require.Len(t, paths, 1)

	written, err := afero.ReadFile(fs, paths[0])
	require.NoError(t, err)
	for _, want := range []string{"Add support for widgets", "Added", "semver_level: major", "DEVSDK-1", "DEVSDK-2"} {
		assert.Contains(t, string(written), want)
	}
}

func TestNewWritesTheSemverLevel(t *testing.T) {
	fs := harkFs(t)

	_, err := runFs(t, fs, "new", "add-widgets", "--title", "Add widgets", "--semver-level", "minor")
	require.NoError(t, err)

	paths, err := afero.Glob(fs, ".hark/changes/*_add-widgets.change.md")
	require.NoError(t, err)
	require.Len(t, paths, 1)

	written, err := afero.ReadFile(fs, paths[0])
	require.NoError(t, err)
	assert.Contains(t, string(written), "semver_level: minor")
}

// A level nobody can read fails the command rather than being written for CI to reject
// later, which matters most to the automation that passes it.
func TestNewRejectsAnUnknownSemverLevel(t *testing.T) {
	_, err := run(t, "new", "add-widgets", "--title", "Add widgets", "--semver-level", "breaking")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "major, minor, patch")
}

func TestNewRejectsExtraArgs(t *testing.T) {
	_, err := run(t, "new", "add-widgets", "unexpected")
	require.Error(t, err)
}

// Each call to newRootCmd must produce an independent tree; flag values must not
// leak between them.
func TestRootCmdIsIndependent(t *testing.T) {
	fs := harkFs(t)

	out, err := runFs(t, fs, "release", "1.1.0", "--pinned-api-version", "2024-01-01")
	require.NoError(t, err)
	assert.Contains(t, out, "1.1.0")

	// A second release with no flag must not pick up the first one's value. It
	// inherits the pinned version from 1.1.0, so the giveaway is the flag not
	// being applied to a conflicting entry.
	_, err = runFs(t, fs, "release", "1.2.0")
	require.NoError(t, err)

	versions, err := afero.ReadFile(fs, ".hark/releases.json")
	require.NoError(t, err)
	assert.Contains(t, string(versions), "1.2.0")
}

// A generated body comes from a file; a hand-written one is inline. Asking for
// both means one of them was going to be silently dropped.
func TestNewBodyFile(t *testing.T) {
	fs := harkFs(t)
	require.NoError(t, afero.WriteFile(fs, "diff.txt", []byte("* Add support for `widgets`\n"), 0o644))

	_, err := runFs(t, fs, "new", "update-generated-code",
		"--title", "Update generated code", "--pr-url", "https://github.com/stripe/stripe-go/pull/1",
		"--stripe-api-change", "--body-file", "diff.txt")
	require.NoError(t, err)

	paths, err := afero.Glob(fs, ".hark/changes/*_update-generated-code.change.md")
	require.NoError(t, err)
	require.Len(t, paths, 1)

	written, err := afero.ReadFile(fs, paths[0])
	require.NoError(t, err)
	assert.Contains(t, string(written), "is_stripe_api_change: true")
	assert.Contains(t, string(written), "* Add support for `widgets`")
}

func TestDateFlag(t *testing.T) {
	fs := harkFs(t)
	_, err := runFs(t, fs, "new", "add-widgets", "--title", "Add widgets",
		"--pr-url", "https://github.com/stripe/stripe-go/pull/1", "--date", "2024-02-28")
	require.NoError(t, err)
	paths, err := afero.Glob(fs, ".hark/changes/2024-02-28_*_add-widgets.change.md")
	require.NoError(t, err)
	require.Len(t, paths, 1)

	_, err = runFs(t, fs, "release", "1.1.0", "--date", "2024-02-29")
	require.NoError(t, err)
	out, err := afero.ReadFile(fs, "CHANGELOG.md")
	require.NoError(t, err)
	assert.Contains(t, string(out), "1.1.0 - 2024-02-29")

	_, err = runFs(t, fs, "release", "1.1.0", "--date", "2024-03-01")
	require.ErrorContains(t, err, "released_on")
}

func TestInvalidDateFlag(t *testing.T) {
	for _, command := range [][]string{{"new", "add-widgets"}, {"release", "1.1.0"}} {
		for _, date := range []string{"", "2025-02-29", "2024-2-29", "2024-02-29T00:00:00Z"} {
			_, err := runFs(t, harkFs(t), append(command, "--date", date)...)
			require.ErrorContains(t, err, "invalid --date")
		}
	}
}

func TestNewRejectsBothBodyFlags(t *testing.T) {
	_, err := runFs(t, harkFs(t), "new", "add-widgets",
		"--title", "Add widgets", "--body", "inline", "--body-file", "diff.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not both")
}
