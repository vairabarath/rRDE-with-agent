package commands

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
)

// APIClientInterface defines methods for interacting with the controller
type APIClientInterface interface {
	ListAgents() (map[string]interface{}, error)
	GetAgent(agentID string) (map[string]interface{}, error)
	ProtectPort(agentID string, port int, protocol string) error
	UnprotectPort(agentID string, port int) error
	PingAgent(agentID string) error
}

// getAPIClient extracts API client from command context
func getAPIClient(cmd *cobra.Command) APIClientInterface {
	client, _ := cmd.Context().Value("apiClient").(APIClientInterface)
	return client
}

// formatTimeSince formats a time as "X ago"
func formatTimeSince(t time.Time) string {
	duration := time.Since(t)

	if duration < time.Minute {
		return fmt.Sprintf("%ds ago", int(duration.Seconds()))
	} else if duration < time.Hour {
		return fmt.Sprintf("%dm ago", int(duration.Minutes()))
	} else if duration < 24*time.Hour {
		return fmt.Sprintf("%dh ago", int(duration.Hours()))
	} else {
		return fmt.Sprintf("%dd ago", int(duration.Hours()/24))
	}
}

// truncate truncates a string to maxLen
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-2] + ".."
}

// printSuccess prints a success message
func printSuccess(message string) {
	fmt.Printf("✓ %s\n", message)
}

// printError prints an error message
func printError(message string) {
	fmt.Fprintf(os.Stderr, "✗ %s\n", message)
}
