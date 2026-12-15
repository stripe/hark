package changelog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/stripe/hark/changefile"
	"github.com/stripe/hark/releases"
)

type releaseCandidate struct {
	CurrentVersion    string `json:"currentVersion"`
	Version           string `json:"version"`
	HasPendingChanges bool   `json:"hasPendingChanges"`
}

// InspectNextVersion reports the next stable version implied by the supplied changefiles.
func InspectNextVersion(ctx context.Context, opts Options, paths []string) error {
	opts = opts.withDefaults()
	if err := rejectSymlinks(opts); err != nil {
		return err
	}
	changes, err := inspectChangefiles(ctx, opts, paths)
	if err != nil {
		return err
	}

	bumps := map[string]int{
		changefile.SemverLevelMajor: 0,
		changefile.SemverLevelMinor: 1,
		changefile.SemverLevelPatch: 2,
	}
	bump := 2
	for _, change := range changes {
		rank, ok := bumps[change.SemverLevel]
		if !ok {
			return fmt.Errorf("%s: invalid semver level %q", change.Path, change.SemverLevel)
		}
		bump = min(bump, rank)
	}
	hasChanges := len(changes) > 0

	var current string
	ledger, err := releases.ReadFile(opts.Fs, opts.releasesPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if ledger != nil {
		for _, entry := range ledger.Releases {
			if channel, ok := releases.Channel(entry.Version); ok && channel == releases.ChannelGA {
				if releases.Compare(entry.Version, current) > 0 {
					current = entry.Version
				}
			}
		}
	}
	out := json.NewEncoder(opts.Out)
	if current == "" {
		if hasChanges {
			return fmt.Errorf("%s: supplied changefiles require a stable release baseline in %s", opts.Root, opts.releasesPath())
		}
		return out.Encode(nil)
	}

	parts := strings.Split(current, ".")
	n, err := strconv.Atoi(parts[bump])
	if err != nil || n == math.MaxInt {
		return fmt.Errorf("cannot bump stable version %q", current)
	}
	parts[bump] = strconv.Itoa(n + 1)
	for i := bump + 1; i < len(parts); i++ {
		parts[i] = "0"
	}
	return out.Encode(releaseCandidate{current, strings.Join(parts, "."), hasChanges})
}
