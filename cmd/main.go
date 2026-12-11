// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/adminserver"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/notify"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/cobra"

	"os/signal"
	"syscall"

	_ "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	typedcorev1 "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var runscheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(runscheme))

	utilruntime.Must(corev1.AddToScheme(runscheme))
}

const (
	CLIName = "node-problem-detector-for-sail"
)

func main() {
	if err := NewCommand().Execute(); err != nil {
		fmt.Printf("ERROR: %v\n", err)
		os.Exit(1)
	}
}

// NewCommand returns a new instance of an Arena command
func NewCommand() *cobra.Command {
	report := make(chan *specs.Report)
	frameworkConfig := framework.NewConfig()
	notifyConfig := &notify.NotifierConfig{
		ReportChan: report,
	}
	manager := framework.GetManager()
	var command = &cobra.Command{
		Use:          CLIName,
		Short:        fmt.Sprintf("%v is a tool for diagnosing PPU node health", CLIName),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := manager.ValidateCmdOptions(); err != nil {
				return fmt.Errorf("failed to validate checker config: %v", err)
			}

			return Run(manager, frameworkConfig, notifyConfig)
		},
	}

	frameworkConfig.AddCmdOptions(command)
	notifyConfig.AddCmdOptions(command)
	manager.AddCmdOptions(command)
	command.Flags().SortFlags = false
	addKlogFlags(command)
	return command
}

func addKlogFlags(command *cobra.Command) {
	command.PersistentFlags().AddGoFlagSet(log.GetFlagSet())
}

func Run(manager *framework.Manager, frameworkConfig *framework.Config, notifyConfig *notify.NotifierConfig) error {
	logger := log.GetLogger().WithName("init")
	clientSet, recorder, cli, err := initClient(logger, notifyConfig.KubeFile)
	if err != nil {
		return fmt.Errorf("failed to init kube client: %v", err)
	}

	node, err := getNodeRetry(cli)
	if err != nil {
		return fmt.Errorf("failed to get node: %v", err)
	}

	if err := manager.Init(frameworkConfig, node.Labels, framework.WithClient(cli)); err != nil {
		return fmt.Errorf("failed to init manager: %v", err)
	}

	defer manager.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	report := make(chan *specs.Report, 1)
	notifyConfig.ReportChan = report

	notifier, err := notify.NewNotifier(notifyConfig, clientSet, recorder, cli)
	if err != nil {
		return fmt.Errorf("failed to create notifier: %v", err)
	}

	go notifier.Run(ctx)

	go manager.Serve(ctx, report)

	// Start the process-level unified admin server (unix socket HTTP: dmesg manual resolution,
	// dynamic log level adjustment, etc.). Checker routes are already registered during manager.Init.
	if frameworkConfig.AdminSock != "" {
		go func() {
			if err := adminserver.Serve(ctx, log.GetLogger().WithName("admin-server"), frameworkConfig.AdminSock); err != nil {
				logger.Error(err, "admin server exited unexpectedly", "sock", frameworkConfig.AdminSock)
			}
		}()
	}

	fileCheckTicker := time.NewTicker(5 * time.Second)
	defer fileCheckTicker.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	var cleanup = func() {
		cancel()
		time.Sleep(2 * time.Second)
	}

	for {
		select {
		case <-sigCh:
			logger.Info("Received OS signal, shutting down...")
			cleanup()
			return nil

		case <-fileCheckTicker.C:
			if _, err := os.Stat(frameworkConfig.SQLiteDBPath); os.IsNotExist(err) {
				logger.Info("Monitor file removed, shutting down...", "file", frameworkConfig.SQLiteDBPath)
				cleanup()
				return nil
			}
		}
	}
}

func initClient(logger logr.Logger, kubeFile string) (*kubernetes.Clientset, record.EventRecorder, client.Client, error) {

	nodeName := utils.GetNodeName()
	if nodeName == "" {
		return nil, nil, nil, fmt.Errorf("node name is empty")
	}

	_, restConfig, clientSet, err := utils.InitKubeClient(types.KubeConfig{
		KubeFile: kubeFile,
	})

	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to init kube client: %v", err)
	}

	cli, err := client.New(restConfig, client.Options{
		Scheme: runscheme,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create client: %v", err)
	}

	eventBroadcaster := record.NewBroadcaster()
	eventBroadcaster.StartLogging(func(format string, args ...interface{}) {
		logger.V(3).Info(fmt.Sprintf(format, args...))
	})

	eventBroadcaster.StartRecordingToSink(&typedcorev1.EventSinkImpl{
		Interface: clientSet.CoreV1().Events("default"),
	})

	recorder := eventBroadcaster.NewRecorder(
		runscheme,
		corev1.EventSource{
			Component: CLIName,
			Host:      nodeName,
		},
	)
	return clientSet, recorder, cli, nil
}

func getNodeRetry(cli client.Client) (*corev1.Node, error) {
	node := &corev1.Node{}
	nodeName := utils.GetNodeName()
	var getNode = func() (*corev1.Node, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := cli.Get(ctx, client.ObjectKey{Name: nodeName}, node)
		return node, err
	}

	var getErr error

	for i := 0; i < 3; i++ {
		node, err := getNode()
		if err == nil {
			return node, nil
		} else {
			getErr = err
		}
		time.Sleep(5 * time.Second)
	}

	return nil, fmt.Errorf("failed to get node %s: %v", nodeName, getErr)
}
