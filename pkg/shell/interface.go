// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package shell

import "context"

type Shell interface {
	Command(cmd ...string) Shell
	Retry(count int) Shell
	Timeout(seconds int) Shell
	Dir(dir string) Shell
	NoLogger() Shell
	NoShell() Shell
	Chroot(dir string) Shell
	Env(envs ...string) Shell
	Context(ctx context.Context) Shell
	Run() *Return
}
