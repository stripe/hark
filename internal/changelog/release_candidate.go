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

// ReleaseCandidate reports the next stable release for a single Hark root.
// An idle root with a baseline reports a patch candidate for dependency releases.
func ReleaseCandidate(ctx context.Context, opts Options) error {
	opts = opts.withDefaults()
	if err := rejectSymlinks(opts); err != nil {
		return err
	}

	bumps := map[string]int{
		changefile.SemverLevelMajor: 0,
		changefile.SemverLevelMinor: 1,
		changefile.SemverLevelPatch: 2,
	}
	bump, pending := 2, false
	if _, err := opts.Fs.Stat(opts.changesDir()); err == nil {
		changes, err := changefile.ReadAllOrFail(ctx, opts.Fs, opts.changesDir(), opts.ReadOptions)
		if err != nil {
			return err
		}
		for _, change := range changes {
			if change.ReleasedInVersion != "" {
				continue
			}
			rank, ok := bumps[change.Level()]
			if !ok {
				return fmt.Errorf("%s: invalid semver level %q", change.SourcePath, change.Level())
			}
			bump, pending = min(bump, rank), true
		}
	} else if !os.IsNotExist(err) {
		return err
	}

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
		if pending {
			return fmt.Errorf("%s: pending changefiles require a stable release baseline in %s", opts.Root, opts.releasesPath())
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
	return out.Encode(releaseCandidate{current, strings.Join(parts, "."), pending})
}
