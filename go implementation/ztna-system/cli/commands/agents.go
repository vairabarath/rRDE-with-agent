package commands

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

// AgentsCmd is the parent command for agent operations
var AgentsCmd = &cobra.Command{
	Use:   "agents",
	Short: "Manage agents",
	Long:  "View and manage registered ZTNA agents",
}

// AgentsListCmd lists all registered agents
var AgentsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all registered agents",
	Long:  "Display a list of all agents that have registered with the controller",
	RunE:  runAgentsList,
}

// AgentsShowCmd shows detailed information about a specific agent
var AgentsShowCmd = &cobra.Command{
	Use:   "show [agent-id]",
	Short: "Show detailed information about an agent",
	Long:  "Display detailed information about a specific agent including status, policies, and recent commands",
	Args:  cobra.ExactArgs(1),
	RunE:  runAgentsShow,
}

func init() {
	AgentsCmd.AddCommand(AgentsListCmd)
	AgentsCmd.AddCommand(AgentsShowCmd)
}

func runAgentsList(cmd *cobra.Command, args []string) error {
	apiClient := getAPIClient(cmd)

	result, err := apiClient.ListAgents()
	if err != nil {
		return fmt.Errorf("failed to list agents: %v", err)
	}

	agents := result["agents"].([]interface{})
	count := int(result["count"].(float64))

	if count == 0 {
		fmt.Println("No agents registered")
		return nil
	}

	// Print header
	fmt.Printf("%-12s %-20s %-15s %-10s %-10s %-20s\n",
		"ID", "HOSTNAME", "IP ADDRESS", "OS", "STATUS", "LAST HEARTBEAT")
	fmt.Println("-------------------------------------------------------------------------------------")

	// Print agents
	for _, a := range agents {
		agent := a.(map[string]interface{})

		id := agent["ID"].(string)
		hostname := agent["Hostname"].(string)
		ipAddr := agent["IPAddress"].(string)
		os := agent["OS"].(string)
		status := agent["Status"].(string)

		lastHB := "never"
		if agent["LastHeartbeat"] != nil {
			hbStr := agent["LastHeartbeat"].(string)
			if hbTime, err := time.Parse(time.RFC3339, hbStr); err == nil {
				lastHB = formatTimeSince(hbTime)
			}
		}

		fmt.Printf("%-12s %-20s %-15s %-10s %-10s %-20s\n",
			truncate(id, 10),
			truncate(hostname, 20),
			ipAddr,
			os,
			status,
			lastHB,
		)
	}

	fmt.Printf("\nTotal: %d agents\n", count)
	return nil
}

func runAgentsShow(cmd *cobra.Command, args []string) error {
	agentID := args[0]
	apiClient := getAPIClient(cmd)

	result, err := apiClient.GetAgent(agentID)
	if err != nil {
		return fmt.Errorf("failed to get agent: %v", err)
	}

	// 1. Safely extract the agent object
	agent, ok := result["agent"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid response format: 'agent' field missing or malformed")
	}

	// 2. Safely extract policies (default to empty slice if nil)
	var policies []interface{}
	if p, ok := result["policies"].([]interface{}); ok {
		policies = p
	}

	// 3. Safely extract commands (default to empty slice if nil)
	var commands []interface{}
	if c, ok := result["commands"].([]interface{}); ok {
		commands = c
	}

	// --- Print agent details ---
	fmt.Println("========================================")
	fmt.Println("Agent Details")
	fmt.Println("========================================")

	// Use safe helper to avoid panics on individual fields
	fmt.Printf("ID:              %v\n", agent["ID"])
	fmt.Printf("Hostname:        %v\n", agent["Hostname"])
	fmt.Printf("IP Address:      %v\n", agent["IPAddress"])
	fmt.Printf("OS:              %v\n", agent["OS"])
	fmt.Printf("Version:         %v\n", agent["Version"])
	fmt.Printf("Certificate CN:  %v\n", agent["CertificateCN"])
	fmt.Printf("Status:          %v\n", agent["Status"])

	if regStr, ok := agent["RegisteredAt"].(string); ok {
		if regAt, err := time.Parse(time.RFC3339, regStr); err == nil {
			fmt.Printf("Registered:      %s\n", regAt.Format("2006-01-02 15:04:05"))
		}
	}

	if agent["LastHeartbeat"] != nil {
		if hbStr, ok := agent["LastHeartbeat"].(string); ok {
			if hbTime, err := time.Parse(time.RFC3339, hbStr); err == nil {
				fmt.Printf("Last Heartbeat:  %s (%s)\n",
					hbTime.Format("2006-01-02 15:04:05"),
					formatTimeSince(hbTime))
			}
		}
	} else {
		fmt.Printf("Last Heartbeat:  never\n")
	}

	// --- Print active policies ---
	fmt.Println("\nActive Policies:")
	fmt.Println("----------------")

	if len(policies) == 0 {
		fmt.Println("  No active policies")
	} else {
		for _, p := range policies {
			policy, ok := p.(map[string]interface{})
			if !ok {
				continue
			}

			// Note: JSON numbers are float64 in interface{}
			port := 0
			if val, ok := policy["Port"].(float64); ok {
				port = int(val)
			}

			protocol, _ := policy["Protocol"].(string)
			action, _ := policy["Action"].(string)

			appliedAt := "unknown"
			if apStr, ok := policy["AppliedAt"].(string); ok {
				if t, err := time.Parse(time.RFC3339, apStr); err == nil {
					appliedAt = t.Format("2006-01-02 15:04:05")
				}
			}

			fmt.Printf("  - Port %d (%s) - %s - Applied: %s\n",
				port, protocol, action, appliedAt)
		}
	}

	// --- Print recent commands ---
	fmt.Println("\nRecent Commands:")
	fmt.Println("----------------")

	if len(commands) == 0 {
		fmt.Println("  No commands sent")
	} else {
		for _, c := range commands {
			command, ok := c.(map[string]interface{})
			if !ok {
				continue
			}

			cmdType, _ := command["Type"].(string)
			cmdStatus, _ := command["Status"].(string)
			cmdID, _ := command["ID"].(string)
			shortID := "unknown"
			if len(cmdID) > 8 {
				shortID = cmdID[:8]
			}

			sentAt := "unknown"
			if sStr, ok := command["SentAt"].(string); ok {
				if t, err := time.Parse(time.RFC3339, sStr); err == nil {
					sentAt = t.Format("15:04:05")
				}
			}

			fmt.Printf("  - %s: %s (%s) - %s\n",
				sentAt, cmdType, cmdStatus, shortID)
		}
	}

	return nil
}
