package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

// ProtectCmd sends a PROTECT command to an agent
var ProtectCmd = &cobra.Command{
	Use:   "protect",
	Short: "Protect a port on an agent",
	Long:  "Send a PROTECT command to an agent to block LAN access to a specific port",
	RunE:  runProtect,
}

// UnprotectCmd sends an UNPROTECT command to an agent
var UnprotectCmd = &cobra.Command{
	Use:   "unprotect",
	Short: "Unprotect a port on an agent",
	Long:  "Send an UNPROTECT command to an agent to remove protection from a port",
	RunE:  runUnprotect,
}

var (
	protectAgent      string
	protectPort       int
	protectProtocol   string
	unprotectAgent    string
	unprotectPort     int
)

func init() {
	ProtectCmd.Flags().StringVar(&protectAgent, "agent", "", "Agent ID (required)")
	ProtectCmd.Flags().IntVar(&protectPort, "port", 0, "Port number to protect (required)")
	ProtectCmd.Flags().StringVar(&protectProtocol, "protocol", "TCP", "Protocol (TCP, UDP, or BOTH)")
	ProtectCmd.MarkFlagRequired("agent")
	ProtectCmd.MarkFlagRequired("port")

	UnprotectCmd.Flags().StringVar(&unprotectAgent, "agent", "", "Agent ID (required)")
	UnprotectCmd.Flags().IntVar(&unprotectPort, "port", 0, "Port number to unprotect (required)")
	UnprotectCmd.MarkFlagRequired("agent")
	UnprotectCmd.MarkFlagRequired("port")
}

func runProtect(cmd *cobra.Command, args []string) error {
	apiClient := getAPIClient(cmd)

	fmt.Println("Sending PROTECT command...")
	fmt.Printf("  Agent:    %s\n", protectAgent)
	fmt.Printf("  Port:     %d\n", protectPort)
	fmt.Printf("  Protocol: %s\n", protectProtocol)
	fmt.Println()

	err := apiClient.ProtectPort(protectAgent, protectPort, protectProtocol)
	if err != nil {
		return fmt.Errorf("failed to protect port: %v", err)
	}

	fmt.Println("✓ PROTECT command sent successfully!")
	fmt.Println()
	fmt.Println("The agent will:")
	fmt.Println("  1. Apply iptables rules")
	fmt.Println("  2. Block LAN access to port", protectPort)
	fmt.Println("  3. Allow localhost access")
	fmt.Println("  4. Send confirmation back to controller")
	fmt.Println()
	fmt.Printf("Check status: ztna-cli agents show %s\n", protectAgent)

	return nil
}

func runUnprotect(cmd *cobra.Command, args []string) error {
	apiClient := getAPIClient(cmd)

	fmt.Println("Sending UNPROTECT command...")
	fmt.Printf("  Agent: %s\n", unprotectAgent)
	fmt.Printf("  Port:  %d\n", unprotectPort)
	fmt.Println()

	err := apiClient.UnprotectPort(unprotectAgent, unprotectPort)
	if err != nil {
		return fmt.Errorf("failed to unprotect port: %v", err)
	}

	fmt.Println("✓ UNPROTECT command sent successfully!")
	fmt.Println()
	fmt.Println("The agent will:")
	fmt.Println("  1. Remove iptables rules")
	fmt.Println("  2. Allow LAN access to port", unprotectPort)
	fmt.Println("  3. Send confirmation back to controller")
	fmt.Println()
	fmt.Printf("Check status: ztna-cli agents show %s\n", unprotectAgent)

	return nil
}
