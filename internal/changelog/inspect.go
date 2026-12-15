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

type InspectOptions struct {
	Bump bool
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

	if inspectOpts.Bump {
		return writeBump(opts.Out, results)
	}
	return json.NewEncoder(opts.Out).Encode(results)
}

func writeBump(out io.Writer, results []Inspection) error {
	ranks := map[string]int{
		changefile.SemverLevelPatch: 1,
		changefile.SemverLevelMinor: 2,
		changefile.SemverLevelMajor: 3,
	}
	var bump string
	for _, result := range results {
		rank, ok := ranks[result.SemverLevel]
		if !ok {
			return fmt.Errorf("%s: invalid semver level %q", result.Path, result.SemverLevel)
		}
		if rank > ranks[bump] {
			bump = result.SemverLevel
		}
	}
	if bump == "" {
		return nil
	}
	_, err := fmt.Fprintln(out, bump)
	return err
}
