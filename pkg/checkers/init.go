// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checkers

import (
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/dmesg"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/k8snode"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/kernel"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
)

func init() {
	m := framework.GetManager()
	framework.NewChecker(
		hgml.NewHgmlChecker(),
		m,
		framework.WithCheckerName(hgml.CheckerName),
		framework.WithMinCheckInterval(60),
	)

	framework.NewChecker(
		dmesg.NewDmesgChecker(),
		m,
		framework.WithCheckerName(dmesg.CheckerName),
		framework.WithMinCheckInterval(5),
	)

	framework.NewChecker(
		kernel.NewKernelChecker(),
		m,
		framework.WithCheckerName(kernel.CheckerName),
		framework.WithMinCheckInterval(300),
	)

	framework.NewChecker(
		k8snode.NewK8sNodeChecker(),
		m,
		framework.WithCheckerName(k8snode.CheckerName),
		framework.WithMinCheckInterval(300),
	)
}
