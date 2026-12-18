// Package requirechangefile tests the changefile requirement's composite-action shell boundary.
package requirechangefile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type actionStep struct {
	ID    string            `yaml:"id"`
	Name  string            `yaml:"name"`
	Uses  string            `yaml:"uses"`
	If    string            `yaml:"if"`
	Shell string            `yaml:"shell"`
	Run   string            `yaml:"run"`
	Env   map[string]string `yaml:"env"`
	With  map[string]string `yaml:"with"`
}

type actionDefinition struct {
	Inputs map[string]struct {
		Default string `yaml:"default"`
	} `yaml:"inputs"`
	Outputs map[string]struct {
		Value string `yaml:"value"`
	} `yaml:"outputs"`
	Runs struct {
		Using string       `yaml:"using"`
		Steps []actionStep `yaml:"steps"`
	} `yaml:"runs"`
}

func readAction(t *testing.T, path string) actionDefinition {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var action actionDefinition
	require.NoError(t, yaml.Unmarshal(data, &action))
	return action
}

func TestActionWiring(t *testing.T) {
	action := readAction(t, "action.yml")
	assert.Equal(t, "false", action.Inputs["skip-changefile"].Default)
	assert.Equal(t, "${{ steps.skip-decision.outputs.skipped }}", action.Outputs["skipped"].Value)
	require.Len(t, action.Runs.Steps, 3)
	checkbox, decision, presence := action.Runs.Steps[0], action.Runs.Steps[1], action.Runs.Steps[2]
	assert.Equal(t, "opt-out", checkbox.ID)
	assert.Equal(t, "$/actions/opt-out-checkbox", checkbox.Uses)
	assert.Equal(t, map[string]string{"checkbox": "skip-changefile"}, checkbox.With)
	assert.Empty(t, checkbox.If)
	assert.Equal(t, "skip-decision", decision.ID)
	assert.Empty(t, decision.If)
	assert.Equal(t, "bash", decision.Shell)
	assert.Equal(t, map[string]string{
		"SKIP_CHANGEFILE":  "${{ inputs.skip-changefile }}",
		"CHECKBOX_SKIPPED": "${{ steps.opt-out.outputs.skipped }}",
	}, decision.Env)
	assert.NotContains(t, decision.Run, "${{")
	assert.Equal(t, "steps.skip-decision.outputs.skipped != 'true'", presence.If)
	assert.Equal(t, "${{ inputs.working-directory }}", presence.Env["WORKING_DIRECTORY"])

	aggregate := readAction(t, "../checks/action.yml")
	assert.Equal(t, "false", aggregate.Inputs["skip-changefile"].Default)
	require.Len(t, aggregate.Runs.Steps, 3)
	for i, name := range []string{"require-changefile", "require-migration-guide", "validate-changefiles"} {
		step := aggregate.Runs.Steps[i]
		assert.Equal(t, "$/actions/"+name, step.Uses)
		assert.Empty(t, step.If)
		want := map[string]string{"working-directory": "${{ inputs.working-directory }}"}
		switch name {
		case "require-changefile":
			want["skip-changefile"] = "${{ inputs.skip-changefile }}"
		case "validate-changefiles":
			want["hark-from-source"] = "${{ inputs.hark-from-source }}"
		}
		assert.Equal(t, want, step.With)
	}
	assert.Equal(t, "false", aggregate.Inputs["hark-from-source"].Default)
}

func TestSkipDecision(t *testing.T) {
	action := readAction(t, "action.yml")
	decision := action.Runs.Steps[1]
	for _, tt := range []struct {
		name, checkbox, input, want string
	}{
		{"default", "false", action.Inputs["skip-changefile"].Default, "false"},
		{"checkbox", "true", "false", "true"},
		{"input", "false", "true", "true"},
		{"both", "true", "true", "true"},
		{"empty", "false", "", "false"},
		{"uppercase", "false", "TRUE", "false"},
		{"number", "false", "1", "false"},
		{"text", "false", "arbitrary text", "false"},
		{"shell text", "false", "$(exit 42)", "false"},
		{"nonliteral checkbox", "TRUE", "false", "false"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output")
			cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", decision.Run)
			cmd.Env = append(os.Environ(), "SKIP_CHANGEFILE="+tt.input, "CHECKBOX_SKIPPED="+tt.checkbox, "GITHUB_OUTPUT="+output)
			logs, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", logs)
			data, err := os.ReadFile(output)
			require.NoError(t, err)
			assert.Equal(t, "skipped="+tt.want+"\n", string(data))
			if tt.input == "true" {
				assert.Contains(t, string(logs), "Caller input")
			}
			if tt.checkbox == "true" {
				assert.Contains(t, string(logs), "Description checkbox")
			}
		})
	}
}

func TestPresenceCheck(t *testing.T) {
	presence := readAction(t, "action.yml").Runs.Steps[2]
	for _, tt := range []struct {
		name, scenario, directory, wantLog string
		wantError                          bool
	}{
		{"no addition", "unchanged", ".", "adds no changefile", true},
		{"added changefile", "added", ".", ".hark/changes/new.change.md", false},
		{"API error", "error", ".", "", true},
		{"non-root directory", "added", "packages/terraform", "packages/terraform/.hark/changes/new.change.md", false},
		{"normalized directory", "added", "./packages/terraform/", "packages/terraform/.hark/changes/new.change.md", false},
		{"first changefile", "missing-base", ".", ".hark/changes/new.change.md", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			// Stub only the API boundary; execute the action's actual presence-check script.
			stub := `#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == api ]]
[[ "$3" == --jq ]]
case "$2" in
  "repos/test/repo/git/trees/base:${EXPECTED_PATH}") revision=base ;;
  "repos/test/repo/git/trees/head:${EXPECTED_PATH}") revision=head ;;
  *) echo "unexpected API path: $2"; exit 1 ;;
esac
if [[ "$SCENARIO" == error && "$revision" == head ]]; then
  echo 'HTTP 503: Service Unavailable'
  exit 1
fi
if [[ "$SCENARIO" == missing-base && "$revision" == base ]]; then
  echo 'HTTP 404: Not Found'
  exit 1
fi
printf '%s\n' existing.change.md README.md
if [[ "$SCENARIO" != unchanged && "$revision" == head ]]; then
  printf '%s\n' new.change.md
fi
`
			require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(stub), 0o700))
			cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", presence.Run)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"GH_REPO=test/repo", "BASE_SHA=base", "HEAD_SHA=head",
				"WORKING_DIRECTORY="+tt.directory, "SCENARIO="+tt.scenario,
				"EXPECTED_PATH="+filepath.ToSlash(filepath.Join(tt.directory, ".hark/changes")),
			)
			logs, err := cmd.CombinedOutput()
			if tt.wantError {
				require.Error(t, err, "%s", logs)
			} else {
				require.NoError(t, err, "%s", logs)
			}
			if tt.wantLog != "" {
				assert.Contains(t, string(logs), tt.wantLog)
			}
			if tt.wantError {
				assert.NotContains(t, string(logs), "this pull request adds:")
			}
		})
	}
}

func TestNonPullRequestRejectedEvenWithSkipInput(t *testing.T) {
	checkbox := readAction(t, "../opt-out-checkbox/action.yml")
	require.Len(t, checkbox.Runs.Steps, 1)
	step := checkbox.Runs.Steps[0]
	assert.Empty(t, step.If)
	cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", step.Run)
	cmd.Env = append(os.Environ(), "GITHUB_EVENT_NAME=push", "SKIP_CHANGEFILE=true",
		"PR_BODY=- [x] `skip-changefile`", "INPUTS_CHECKBOX=skip-changefile",
		"GITHUB_OUTPUT="+filepath.Join(t.TempDir(), "output"))
	logs, err := cmd.CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, strings.TrimSpace(string(logs)), "This check only runs on pull_request, not push.")
}
