package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/stripe/hark/changefile"
	"github.com/stripe/hark/internal/changelog"
	"github.com/stripe/hark/releases"
)

func newReleaseCmd(g *globalFlags) *cobra.Command {
	var release releases.Release

	long := "Create a new release from pending changefiles.\n\nStamps every unreleased changefile with VERSION, records the release in the releases file, and rebuilds the changelog. It also attempts to add PR links to the changefiles being modified by reading git history, warning about any it can't find a PR for. Is idempotent when run with the same arguments.\n\nThe pinned API version and minimum runtime version carry forward from the previous release unless supplied as flags. If an entry for VERSION already exists, it is used as-is. It's an error to pass a CLI flag that contradicts an existing value.\n\nTo put prose above a release's changes, write it to .hark/" + changelog.IntrosDir + "/" + changelog.IntroName("VERSION")

	cmd := &cobra.Command{
		Use:   "release <VERSION>",
		Short: "Create a new release from pending changefiles",
		Long:  long,
		Args:  cobra.ExactArgs(1),
		RunE: runE(func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("date") {
				if err := changefile.ValidateDate(release.ReleasedOn); err != nil {
					return fmt.Errorf("invalid --date: %w", err)
				}
			}
			release.Version = args[0]
			return changelog.Release(cmd.Context(), g.options(cmd), release)
		}),
	}

	f := cmd.Flags()
	f.StringVar(&release.PinnedAPIVersion, "pinned-api-version", "", "Stripe API version this release pins to")
	f.StringVar(&release.MinimumRuntimeVersion, "minimum-runtime-version", "", "lowest supported version of the host language (e.g. 3.10)")

	f.StringVar(&release.ReleasedOn, "date", "", "date in the release ledger (YYYY-MM-DD; defaults to today for a new release)")

	return cmd
}
