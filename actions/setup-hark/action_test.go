// Package setuphark tests the setup action's build-from-source path.
package setuphark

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
	ID   string            `yaml:"id"`
	Uses string            `yaml:"uses"`
	If   string            `yaml:"if"`
	Run  string            `yaml:"run"`
	With map[string]string `yaml:"with"`
}

type actionDefinition struct {
	Inputs map[string]struct {
		Default string `yaml:"default"`
	} `yaml:"inputs"`
	Outputs map[string]struct {
		Value string `yaml:"value"`
	} `yaml:"outputs"`
	Runs struct {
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

func buildStep(t *testing.T) actionStep {
	t.Helper()
	action := readAction(t, "action.yml")
	require.Len(t, action.Runs.Steps, 2)
	return action.Runs.Steps[0]
}

// runBuild executes the build step's script the way the runner would, returning its logs
// and the contents of the files it reports through.
func runBuild(t *testing.T, path string) (logs, ghPath, ghOutput string, err error) {
	t.Helper()
	bash, lookErr := exec.LookPath("bash")
	require.NoError(t, lookErr)
	actionPath, absErr := filepath.Abs(".")
	require.NoError(t, absErr)

	tmp := t.TempDir()
	pathFile, outputFile := filepath.Join(tmp, "path"), filepath.Join(tmp, "output")
	cmd := exec.Command(bash, "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", buildStep(t).Run)
	cmd.Env = append(os.Environ(),
		"PATH="+path,
		"GITHUB_ACTION_PATH="+actionPath,
		"RUNNER_TEMP="+filepath.Join(tmp, "runner"),
		"GITHUB_PATH="+pathFile,
		"GITHUB_OUTPUT="+outputFile)
	out, err := cmd.CombinedOutput()

	// absent when the script stops before writing them
	p, _ := os.ReadFile(pathFile)
	o, _ := os.ReadFile(outputFile)
	return string(out), string(p), string(o), err
}

func TestWiring(t *testing.T) {
	action := readAction(t, "action.yml")
	assert.Equal(t, "false", action.Inputs["from-source"].Default)
	assert.Equal(t, "${{ steps.install.outputs.version || steps.build.outputs.version }}", action.Outputs["version"].Value)

	// exactly one of the two steps runs, whatever the input is
	build, install := action.Runs.Steps[0], action.Runs.Steps[1]
	assert.Equal(t, "build", build.ID)
	assert.Equal(t, "inputs.from-source == 'true'", build.If)
	assert.Equal(t, "install", install.ID)
	assert.Equal(t, "inputs.from-source != 'true'", install.If)
	assert.NotContains(t, build.Run, "${{")

	validate := readAction(t, "../validate-changefiles/action.yml")
	assert.Equal(t, "false", validate.Inputs["hark-from-source"].Default)
	setup := validate.Runs.Steps[0]
	assert.Equal(t, "$/actions/setup-hark", setup.Uses)
	assert.Equal(t, map[string]string{"from-source": "${{ inputs.hark-from-source }}"}, setup.With)
}

func TestBuildFromSource(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles hark")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not installed")
	}

	logs, ghPath, ghOutput, err := runBuild(t, filepath.Dir(goBin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	require.NoError(t, err, logs)

	// the script runs the binary it built, so this is the build working end to end
	assert.Contains(t, logs, "hark version source")
	assert.Equal(t, "version=source\n", ghOutput)
	require.NotEmpty(t, ghPath)
	assert.FileExists(t, filepath.Join(strings.TrimSpace(ghPath), "hark"))
}

func TestBuildWithoutGo(t *testing.T) {
	logs, ghPath, ghOutput, err := runBuild(t, t.TempDir())
	require.Error(t, err)
	assert.Contains(t, logs, "building hark from source needs Go on PATH")
	assert.Empty(t, ghPath)
	assert.Empty(t, ghOutput)
}
