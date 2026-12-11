# Copyright 2025 flytiger
# SPDX-License-Identifier: Apache-2.0

go run cmd/main.go --Checkers dmesg,hgml,kernel,k8snode --SaveToReportFile /tmp/report.json --LogLevel 8 --EnableNotifier --ConfigPath sample-config.yaml
