package changelog

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/stripe/hark/changefile"
)

// Inspection is the machine-readable result for one explicitly named changefile.
// Path preserves the spelling supplied by the caller.
type Inspection struct {
	Path        string `json:"path"`
	SemverLevel string `json:"semver_level"`
}

// Inspect reads each requested changefile and writes its effective semver level as
// one JSON array. It reads all paths before writing so parse and read failures never
// leave partial JSON on the output stream.
func Inspect(ctx context.Context, opts Options, paths []string) error {
	opts = opts.withDefaults()
	results, err := inspectChangefiles(ctx, opts, paths)
	if err != nil {
		return err
	}
	return json.NewEncoder(opts.Out).Encode(results)
}

// InspectBump writes the highest effective semver bump across the supplied files.
func InspectBump(ctx context.Context, opts Options, paths []string) error {
	opts = opts.withDefaults()
	results, err := inspectChangefiles(ctx, opts, paths)
	if err != nil {
		return err
	}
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
	_, err = fmt.Fprintln(opts.Out, bump)
	return err
}

func inspectChangefiles(ctx context.Context, opts Options, paths []string) ([]Inspection, error) {
	results := make([]Inspection, 0, len(paths))

	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		cf, err := changefile.ReadFile(opts.Fs, path)
		if err != nil {
			return nil, fmt.Errorf("inspecting %s: %w", path, err)
		}
		results = append(results, Inspection{Path: path, SemverLevel: cf.Level()})
	}

	return results, nil
}
