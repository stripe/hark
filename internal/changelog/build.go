package changelog

import (
	"bytes"
	"context"
	"fmt"
	"os"

	"github.com/spf13/afero"

	"github.com/stripe/hark/changefile"
	"github.com/stripe/hark/releases"
)

// compiles every changefile in a repo into a single markdown file.
//
// Changes are grouped by their `released_in_version` property. Within a version, they're ordered by date ascending. Changes without a `released_in_version` are grouped under an "Unreleased" heading.
//
// Versions are rendered based on their position in `releases.json`.
func Build(ctx context.Context, opts Options) error {
	opts = opts.withDefaults()
	// Build doesn't run validate, so it checks for links itself.
	if err := rejectSymlinks(opts); err != nil {
		return err
	}
	config, err := readChangelogConfig(opts)
	if err != nil {
		return err
	}
	return buildWithConfig(ctx, opts, config)
}

func buildWithConfig(ctx context.Context, opts Options, config changelogConfig) error {
	releaseFile, releaseGroups, err := loadAllData(ctx, opts)
	if err != nil {
		return err
	}

	if config.HideEmptyReleases {
		visible := releaseGroups[:0]
		for _, group := range releaseGroups {
			if group.Release == nil || len(group.Changes) > 0 || group.preamble() != "" {
				visible = append(visible, group)
			}
		}
		releaseGroups = visible
	}

	var buf bytes.Buffer
	if err := render(&buf, opts.Root, releaseFile.Metadata, releaseGroups); err != nil {
		return err
	}

	path := opts.changelogPath()
	if err := afero.WriteFile(opts.Fs, path, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	_, err = fmt.Fprintf(opts.Out, "wrote %s (%d versions)\n",
		path, len(releaseFile.Releases))
	return err
}

// loadAllData preps everything we need to render a changelog
func loadAllData(ctx context.Context, opts Options) (*releases.File, []releaseGroup, error) {
	changes, err := changefile.ReadAllOrFail(ctx, opts.Fs, opts.changesDir(), opts.ReadOptions)
	if err != nil {
		return nil, nil, err
	}

	released, err := releases.ReadFile(opts.Fs, opts.releasesPath())
	if err != nil {
		return nil, nil, err
	}

	groups, err := groupChanges(changes, released)
	if err != nil {
		return nil, nil, err
	}

	if err := loadIntros(opts, groups); err != nil {
		return nil, nil, err
	}

	return released, groups, nil
}

// For each release, attach the contents of its intro file if one exists.
func loadIntros(opts Options, groups []releaseGroup) error {
	for i := range groups {
		if groups[i].Release == nil {
			continue // the unreleased group has no version to name a file after
		}

		path := opts.introPath(groups[i].Release.Version)
		data, err := afero.ReadFile(opts.Fs, path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("reading %s: %w", path, err)
		}

		groups[i].Intro = string(data)
	}

	return nil
}
