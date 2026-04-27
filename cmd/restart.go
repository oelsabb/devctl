package cmd

import (
	"github.com/spf13/cobra"
)

func newRestartCmd() *cobra.Command {
	downOpts := &downOptions{}
	upOpts := &upOptions{}

	cmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart services (down then up)",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Propagate shared flags.
			if downOpts.serviceName != "" {
				upOpts.serviceName = downOpts.serviceName
			}
			upOpts.yes = downOpts.yes

			if err := runDown(downOpts); err != nil {
				return err
			}
			return runUp(upOpts)
		},
	}

	cmd.Flags().StringVarP(&downOpts.serviceName, "service", "s", "",
		"restart only this service")
	cmd.Flags().BoolVar(&downOpts.withRemote, "remote", false,
		"include remote/cloud services")
	cmd.Flags().BoolVarP(&downOpts.force, "force", "f", false,
		"force-kill processes")
	cmd.Flags().BoolVarP(&downOpts.yes, "yes", "y", false,
		"skip confirmation prompts")
	cmd.Flags().IntVarP(&upOpts.timeout, "timeout", "t", 60,
		"health check timeout in seconds")
	return cmd
}
