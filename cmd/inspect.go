package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/spf13/cobra"
	"github.com/stripe/hark/internal/changelog"
	"golang.org/x/term"
)

func newInspectCmd(g *globalFlags) *cobra.Command {
	var nextVersion bool
	cmd := &cobra.Command{
		Use:   "inspect [CHANGEFILE...]",
		Short: "Report the effective semver level of changefiles",
		Long: "Report the effective semver level of changefiles. With no path arguments, read a JSON array of paths from stdin.\n\n" +
			"The JSON output is an array in input order. A changefile without semver_level is reported as patch.\n\n" +
			"With --next-version, print one stable release candidate based on the supplied changefiles and the current root's release ledger.",
		RunE: runE(func(cmd *cobra.Command, paths []string) error {
			if len(paths) == 0 {
				in := cmd.InOrStdin()
				if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
					return errors.New("pass changefile paths as arguments or pipe them to stdin")
				}
				var err error
				paths, err = readInspectPaths(in)
				if err != nil {
					return err
				}
			}
			if nextVersion {
				return changelog.InspectNextVersion(cmd.Context(), g.options(cmd), paths)
			}
			return changelog.Inspect(cmd.Context(), g.options(cmd), paths)
		}),
	}
	cmd.Flags().BoolVar(&nextVersion, "next-version", false, "print the next stable version implied by the supplied changefiles")
	return cmd
}

func readInspectPaths(in io.Reader) ([]string, error) {
	data, err := io.ReadAll(in)
	if err != nil {
		return nil, fmt.Errorf("reading changefile paths from stdin: %w", err)
	}

	var paths []string
	if err := json.Unmarshal(data, &paths); err != nil {
		return nil, fmt.Errorf("%w\nPass a JSON array of changefile paths on stdin", err)
	}
	if paths == nil || slices.Contains(paths, "") {
		return nil, errors.New("expected a JSON array of nonempty changefile paths on stdin")
	}
	return paths, nil
}
