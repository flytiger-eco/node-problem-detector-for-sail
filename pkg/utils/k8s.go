// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"fmt"
	"os"
	"os/user"
	"path"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/go-logr/logr"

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

func setupKubeconfig(kubeFile string) (string, error) {
	if kubeFile != "" {
		return kubeFile, nil
	}
	if os.Getenv("KUBECONFIG") != "" {
		return os.Getenv("KUBECONFIG"), nil
	}
	currentUser, err := user.Current()
	if err != nil {
		return "", err
	}
	return path.Join(currentUser.HomeDir, ".kube", "config"), nil
}

func InitKubeClient(args types.KubeConfig) (clientcmd.ClientConfig, *rest.Config, *kubernetes.Clientset, error) {
	var err error
	kubeFile, err := setupKubeconfig(args.KubeFile)
	if err != nil {
		return nil, nil, nil, err
	}
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeFile != "" && IsFileExist(kubeFile) {
		loadingRules.ExplicitPath = kubeFile
	}
	loadingRules.DefaultClientConfig = &clientcmd.DefaultClientConfig
	// staging/src/k8s.io/cli-runtime/pkg/genericclioptions/config_flags.go
	overrides := &clientcmd.ConfigOverrides{ClusterDefaults: clientcmd.ClusterDefaults}
	if args.ClientCertificate != "" {
		overrides.AuthInfo.ClientCertificate = args.ClientCertificate
	}
	if args.ClientKey != "" {
		overrides.AuthInfo.ClientKey = args.ClientKey
	}
	if args.Impersonate != "" {
		overrides.AuthInfo.Impersonate = args.Impersonate
	}
	if args.APIServer != "" {
		overrides.ClusterInfo.Server = args.APIServer
	}
	overrides.ClusterInfo.InsecureSkipTLSVerify = args.InsecureSkipTLSVerify
	clientConfig := clientcmd.NewInteractiveDeferredLoadingClientConfig(loadingRules, overrides, os.Stdin)
	// create rest config
	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, nil, nil, err
	}
	restConfig.QPS = float32(args.QPS)
	restConfig.Burst = args.Burst
	// create the clientset
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, nil, nil, err
	}
	return clientConfig, restConfig, clientset, nil
}

func GetClientAndRecorder(logger logr.Logger, kubeFile string) (*kubernetes.Clientset, record.EventRecorder, client.Client, error) {

	nodeName := GetNodeName()
	if nodeName == "" {
		return nil, nil, nil, fmt.Errorf("node name is empty")
	}

	_, restConfig, clientSet, err := InitKubeClient(types.KubeConfig{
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
			Component: "node-problem-detector-for-sail",
			Host:      nodeName,
		},
	)
	return clientSet, recorder, cli, nil
}

func IsFileExist(filename string) bool {
	var exist = true
	_, err := os.Stat(filename)
	if os.IsNotExist(err) {
		exist = false
	}
	return exist
}
