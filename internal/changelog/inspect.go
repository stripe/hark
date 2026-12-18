package changelog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/stripe/hark/changefile"
)

// Inspection is the machine-readable result for one explicitly named changefile.
// Path preserves the spelling supplied by the caller.
type Inspection struct {
	Path        string `json:"path"`
	SemverLevel string `json:"semver_level"`
}

// InspectOptions selects the shape of Inspect's output.
type InspectOptions struct {
	// ShowNextVersion prints the highest semver level instead of the JSON array.
	ShowNextVersion bool
}

// Inspect reads every requested changefile before writing its effective semver levels.
func Inspect(ctx context.Context, opts Options, paths []string, inspectOpts InspectOptions) error {
	opts = opts.withDefaults()
	results := make([]Inspection, 0, len(paths))

	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}

		cf, err := changefile.ReadFile(opts.Fs, path)
		if err != nil {
			return fmt.Errorf("inspecting %s: %w", path, err)
		}
		results = append(results, Inspection{Path: path, SemverLevel: cf.Level()})
	}

	if inspectOpts.ShowNextVersion {
		return writeNextVersion(opts.Out, results)
	}
	return json.NewEncoder(opts.Out).Encode(results)
}

// nextVersion returns the highest semver level in results, or "" if there are none.
func nextVersion(results []Inspection) (string, error) {
	ranks := map[string]int{
		changefile.SemverLevelPatch: 1,
		changefile.SemverLevelMinor: 2,
		changefile.SemverLevelMajor: 3,
	}
	var highest string
	for _, result := range results {
		rank, ok := ranks[result.SemverLevel]
		if !ok {
			return "", fmt.Errorf("%s: invalid semver level %q", result.Path, result.SemverLevel)
		}
		if rank > ranks[highest] {
			highest = result.SemverLevel
		}
	}
	return highest, nil
}

// writeNextVersion prints the highest semver level in results, or nothing if there are none.
func writeNextVersion(out io.Writer, results []Inspection) error {
	level, err := nextVersion(results)
	if err != nil {
		return err
	}
	if level == "" {
		return nil
	}
	_, err = fmt.Fprintln(out, level)
	return err
}
