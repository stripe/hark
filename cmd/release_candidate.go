package cmd

import (
	"github.com/spf13/cobra"
	"github.com/stripe/hark/internal/changelog"
)

func newReleaseCandidateCmd(global *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:          "release-candidate",
		Short:        "Print the next stable release candidate as JSON",
		Long:         "Print the current and next stable versions and whether there are pending changefiles. A root without pending changes offers its next patch for dependency releases, or null if it has no stable baseline.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: runE(func(command *cobra.Command, _ []string) error {
			return changelog.ReleaseCandidate(command.Context(), global.options(command))
		}),
	}
}
