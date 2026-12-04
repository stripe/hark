package changelog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/afero"
)

type changelogConfig struct {
	HideEmptyReleases bool `json:"hideEmptyReleases"`
}

func readChangelogConfig(opts Options) (changelogConfig, error) {
	var config struct {
		Changelog changelogConfig `json:"changelog"`
	}
	root := opts.Root
	path := filepath.Join(root, HarkDir, "config.json")
	data, err := afero.ReadFile(opts.Fs, path)
	if os.IsNotExist(err) {
		start := filepath.Clean(root)
		// Only the OS filesystem resolves relative paths against the process's working directory.
		if _, ok := opts.Fs.(*afero.OsFs); ok {
			absolute, absErr := filepath.Abs(root)
			if absErr != nil {
				return config.Changelog, absErr
			}
			start = absolute
		}
		for candidate := start; ; candidate = filepath.Dir(candidate) {
			if _, statErr := opts.Fs.Stat(filepath.Join(candidate, ".git")); statErr == nil {
				path = filepath.Join(candidate, HarkDir, "config.json")
				data, err = readInheritedConfig(opts.Fs, path)
				break
			} else if !os.IsNotExist(statErr) {
				return config.Changelog, statErr
			}
			if candidate == filepath.Dir(candidate) {
				break
			}
		}
	}
	if os.IsNotExist(err) {
		return config.Changelog, nil
	}
	if err != nil {
		return config.Changelog, fmt.Errorf("reading %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return config.Changelog, fmt.Errorf("reading %s: %w", path, err)
	}
	return config.Changelog, nil
}

func readInheritedConfig(fs afero.Fs, path string) ([]byte, error) {
	for _, candidate := range []string{filepath.Dir(path), path} {
		info, err := lstat(fs, candidate)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%s is a symbolic link; commit a regular file instead", candidate)
		}
	}
	return afero.ReadFile(fs, path)
}
