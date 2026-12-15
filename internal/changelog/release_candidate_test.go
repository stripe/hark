package changelog

import (
	"bytes"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseCandidate(t *testing.T) {
	const ledger = `{"releases":[{"version":"1.2.4"},{"version":"2.3.4"},{"version":"3.0.0-beta.1"}]}`
	for _, tt := range []struct {
		name, changes, pending, want string
	}{
		{"idle", "", "false", "2.3.5"},
		{"default patch", "title: Fix a bug\n", "true", "2.3.5"},
		{"minor", "title: Add a feature\nsemver_level: minor\n", "true", "2.4.0"},
		{"major", "title: Remove a feature\nsemver_level: major\n", "true", "3.0.0"},
		{"already released", "title: Previously released\nsemver_level: major\nreleased_in_version: 2.3.4\n", "false", "2.3.5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				"2026-09-09_alice_previous.change.md": "---\ntitle: Released\nsemver_level: major\nreleased_in_version: 2.3.4\n---\n",
			}
			if tt.changes != "" {
				files["2026-09-09_alice_candidate.change.md"] = "---\n" + tt.changes + "---\n"
			}
			var out bytes.Buffer
			require.NoError(t, ReleaseCandidate(t.Context(), Options{Fs: buildFixture(t, ledger, files), Out: &out}))
			assert.JSONEq(t, `{"currentVersion":"2.3.4","version":"`+tt.want+`","hasPendingChanges":`+tt.pending+`}`, out.String())
		})
	}
}

func TestReleaseCandidateWithoutBaseline(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, ReleaseCandidate(t.Context(), Options{Fs: afero.NewMemMapFs(), Out: &out}))
	assert.Equal(t, "null\n", out.String())
	fs := buildFixture(t, `{"releases":[]}`, map[string]string{
		"2026-09-09_alice_pending.change.md": "---\ntitle: Pending\n---\n",
	})
	require.ErrorContains(t, ReleaseCandidate(t.Context(), Options{Fs: fs}), "require a stable release baseline")
}
