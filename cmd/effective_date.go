package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/stripe/hark/changefile"
)

func effectiveDateFlag(cmd *cobra.Command, usage string) func() (*time.Time, error) {
	const flag = "effective-date"
	value := cmd.Flags().String(flag, "", usage+" (YYYY-MM-DD; defaults to today)")
	return func() (*time.Time, error) {
		if !cmd.Flags().Changed(flag) {
			return nil, nil
		}
		date, err := time.Parse(changefile.DateFormat, *value)
		if err != nil {
			return nil, fmt.Errorf("invalid --%s %q: expected a date in YYYY-MM-DD format", flag, *value)
		}
		return &date, nil
	}
}
