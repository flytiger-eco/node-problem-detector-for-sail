// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/spf13/cobra"
)

const (
	CONDITION_FROM_KEY = "Detector=npd/gpu"
)

type NotifierConfig struct {
	KubeFile                                     string `json:"kubeFile"`
	ReportChan                                   chan *specs.Report
	ReportFile                                   string `json:"reportFile"`
	UpdateNodeConditionLastHeartbeatTimeInterval int
}

func (n *NotifierConfig) AddCmdOptions(c *cobra.Command) {
	c.Flags().StringVar(&n.KubeFile, "Kubeconfig", n.KubeFile, "specify kubernetes config file")
	c.Flags().StringVar(&n.ReportFile, "ReportFile", n.ReportFile, "Specify report file to save report")
	c.Flags().IntVar(&n.UpdateNodeConditionLastHeartbeatTimeInterval, "UpdateNodeConditionLastHeartbeatTimeInterval", 10, "update node condition last heartbeat time interval in minutes")
}
