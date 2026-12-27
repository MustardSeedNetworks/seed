package main

import (
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

func initLicensesCmd(state *cliState) {
	state.rootCmd.AddCommand(&cobra.Command{
		Use:   "licenses",
		Short: "Print the licenses of the software built into Seed",
		Long: `Print the software by others that is built into Seed, with its licenses and
notices. Settings links to the same list, under About.

For the license of this Seed, see 'seed license status'.`,
		Example: `  seed licenses | less`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			list, err := api.LicenseList()
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(list)
			return err
		},
	})
}
