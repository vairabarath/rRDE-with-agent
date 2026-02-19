package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/ztna-system/cli/commands"
)

const Version = "0.1.0"

var (
	controllerURL string
	rootCmd       = &cobra.Command{
		Use:   "ztna-cli",
		Short: "ZTNA CLI - Command-line interface for ZTNA system",
		Long:  "Command-line tool to manage ZTNA agents, policies, and commands",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			// Initialize API client and inject into context
			apiClient := NewAPIClient(controllerURL)
			ctx := context.WithValue(cmd.Context(), "apiClient", apiClient)
			cmd.SetContext(ctx)
		},
	}
)

func init() {
	rootCmd.PersistentFlags().StringVar(&controllerURL, "controller", GetDefaultAPIURL(), "Controller API URL")

	// Add version command
	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("ztna-cli version %s\n", Version)
		},
	})

	// Add command groups
	rootCmd.AddCommand(commands.AgentsCmd)
	rootCmd.AddCommand(commands.ProtectCmd)
	rootCmd.AddCommand(commands.UnprotectCmd)
	rootCmd.AddCommand(commands.PingCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
