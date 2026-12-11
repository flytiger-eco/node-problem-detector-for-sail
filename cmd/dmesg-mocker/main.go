// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "dmesg-mocker",
		Short: "A tool to mock PPU (alixpu) xid errors",
		Run: func(cmd *cobra.Command, args []string) {
			cmd.HelpFunc()(cmd, args)
		},
	}

	rootCmd.AddCommand(NewPpuXidCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Printf("ERROR: failed to run dmesg mocker: %v\n", err)
		os.Exit(1)
	}
}

func NewPpuXidCmd() *cobra.Command {
	ppuId := "11"
	xidCode := "2703"
	busID := "0001:0b:00.0"
	ppuData := ""
	spaceFormat := false
	cmd := &cobra.Command{
		Use:   "ppu",
		Short: "Log PPU (alixpu) XID error to /dev/kmsg",
		Run: func(cmd *cobra.Command, args []string) {
			line := buildPpuXidLogLine(ppuId, xidCode, busID, ppuData, spaceFormat)
			logToKmsg([]string{line})
		},
	}

	cmd.Flags().StringVar(&xidCode, "xid", xidCode, "PPU XID error code (required)")
	cmd.Flags().StringVar(&ppuId, "ppuid", ppuId, "PPU id")
	cmd.Flags().StringVar(&busID, "busid", busID, "PPU PCI Bus ID")
	cmd.Flags().StringVar(&ppuData, "data", ppuData, "PPU Xid Message data (optional)")
	// space-format simulates the new driver log format (PPU0007 defgi Xid); the default is the old format (PPU0007_default_gi Xid).
	// The two formats verify the dmesg parsing regex's tolerance for format variants.
	cmd.Flags().BoolVar(&spaceFormat, "space-format", false, "Emit space-separated format (PPU0007 defgi Xid) instead of underscore format")
	cmd.MarkFlagRequired("xid")
	return cmd
}

func buildPpuXidLogLine(ppuId string, xid string, busID string, data string, spaceFormat bool) string {
	if data == "" {
		data = "pid=-1, engine fault"
	}
	if spaceFormat {
		return fmt.Sprintf("[alixpu] PPU%s defgi Xid (%s): %s, %s", ppuId, busID, xid, data)
	}
	return fmt.Sprintf("[alixpu] PPU%s_default_gi Xid (%s): %s, %s", ppuId, busID, xid, data)
}

func logToKmsg(line []string) {
	// Write to /dev/kmsg
	kmsgFile, err := os.OpenFile("/dev/kmsg", os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fmt.Println("Error opening /dev/kmsg:", err)
		return
	}
	defer kmsgFile.Close()
	for _, msg := range line {
		_, err := kmsgFile.WriteString(msg + "\n")
		if err != nil {
			fmt.Println("Error writing to /dev/kmsg:", err)
			return
		}
		fmt.Println("Logged to /dev/kmsg:", msg)
	}
}
