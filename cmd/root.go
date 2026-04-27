package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "devctl",
	Short: "Orchestrate local and remote development services",
	Long: `devctl starts, stops, and monitors the services your project needs —
Docker containers, processes, databases, queues, and remote cloud instances.

Configuration is read from devctl.yml in the current directory.
Run 'devctl init' to generate a starter config.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "",
		"config file (default: devctl.yml)")

	rootCmd.AddCommand(
		newUpCmd(),
		newDownCmd(),
		newRestartCmd(),
		newStatusCmd(),
		newLogsCmd(),
		newDoctorCmd(),
		newInitCmd(),
		newCleanCmd(),
	)
}
