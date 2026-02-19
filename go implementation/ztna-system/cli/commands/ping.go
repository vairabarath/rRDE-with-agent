package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

// PingCmd sends a PING command to an agent
var PingCmd = &cobra.Command{
	Use:   "ping [agent-id]",
	Short: "Ping an agent",
	Long:  "Send a PING command to test connectivity with an agent",
	Args:  cobra.ExactArgs(1),
	RunE:  runPing,
}

func runPing(cmd *cobra.Command, args []string) error {
	agentID := args[0]
	apiClient := getAPIClient(cmd)

	fmt.Printf("Pinging agent %s...\n", agentID)

	err := apiClient.PingAgent(agentID)
	if err != nil {
		return fmt.Errorf("ping failed: %v", err)
	}

	fmt.Println("✓ PONG received!")
	fmt.Println("Agent is online and responding to commands.")

	return nil
}
