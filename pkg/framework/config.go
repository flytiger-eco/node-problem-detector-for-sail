// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"fmt"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/adminserver"
	"github.com/spf13/cobra"
)

func NewConfig() *Config {
	return &Config{}
}

func (c *Config) AddCmdOptions(cmd *cobra.Command) {
	c.AddFlagSet(cmd)
}

type Config struct {
	SQLiteDBPath         string   `json:"sqliteDBPath" yaml:"sqliteDBPath"`
	LogLevel             int      `json:"logLevel" yaml:"logLevel"`
	LogLevelFile         string   `json:"logLevelFile" yaml:"logLevelFile"`
	CheckerNames         []string `json:"-" yaml:"-"`
	SkippedCheckingItems []string `json:"skippedCheckingItems" yaml:"skippedCheckingItems"`
	ConfigPath           string   `json:"configPath" yaml:"configPath"`
	// AdminSock is the process-level unified admin server (dmesg manual resolution, log level adjustment, etc.)
	// unix socket path; empty disables it.
	AdminSock string `json:"adminSock" yaml:"adminSock"`
}

func (c *Config) AddFlagSet(cmd *cobra.Command) {
	cmd.Flags().StringVar(&c.SQLiteDBPath, "SqliteDBPath", "/etc/node-problem-detector-for-sail/db.sqlite3", "SQLite database path")
	cmd.Flags().IntVar(&c.LogLevel, "LogLevel", 0, "Log level")
	cmd.Flags().StringVar(&c.ConfigPath, "ConfigPath", "", "Specify the directory of config file")
	cmd.Flags().StringVar(&c.LogLevelFile, "LogLevelFile", "/tmp/node-problem-detector-for-sail-loglevel.txt", "Log level for file")
	cmd.Flags().StringSliceVar(&c.CheckerNames, "Checker", []string{"all"}, "Specify the diagnoser to run")
	cmd.Flags().StringSliceVar(&c.SkippedCheckingItems, "SkipCheckingItem", []string{}, "Specify the checking items to skip")
	cmd.Flags().StringVar(&c.AdminSock, "AdminSock", adminserver.DefaultSockPath,
		"Unix socket path of the unified admin HTTP server (empty to disable)")
}

func (c *Config) Validate() error {
	if c.SQLiteDBPath == "" {
		return fmt.Errorf("sqliteDBPath is empty")
	}
	if c.LogLevel < 0 {
		return fmt.Errorf("logLevel is invalid")
	}
	return nil
}
