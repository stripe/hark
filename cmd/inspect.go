package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/stripe/hark/internal/changelog"
	"golang.org/x/term"
)

func newInspectCmd(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "inspect [CHANGEFILE...]",
		Short: "Report the effective semver level of changefiles",
		Long: "Report the effective semver level of changefiles. With no path arguments, read a JSON array of paths or one path per line from stdin.\n\n" +
			"The JSON output is an array in input order. A changefile without semver_level is reported as patch.",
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
			return changelog.Inspect(cmd.Context(), g.options(cmd), paths)
		}),
	}
}

// readInspectPaths recognizes a JSON array by its opening bracket. In a line
// list, paths are taken literally apart from the line endings.
func readInspectPaths(in io.Reader) ([]string, error) {
	data, err := io.ReadAll(in)
	if err != nil {
		return nil, fmt.Errorf("reading changefile paths from stdin: %w", err)
	}

	var paths []string
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &paths); err != nil {
			return nil, fmt.Errorf("decoding changefile paths from stdin: %w", err)
		}
		if slices.Contains(paths, "") {
			return nil, errors.New("expected nonempty changefile paths in the JSON array")
		}
		return paths, nil
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		if path := strings.TrimSuffix(line, "\r"); path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
