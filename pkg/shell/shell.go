// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/go-logr/logr"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
)

var ErrExecCommandTimeout = fmt.Errorf("signal: killed")

type Return struct {
	command  string
	exitCode int
	exitErr  error
	stderr   string
	stdout   string
	duration time.Duration
}

func NewReturn() *Return {
	return &Return{}
}

func (r *Return) SetupMockCommand(cmd ...string) *Return {
	r.command = strings.Join(cmd, " ")
	return r
}

func (r *Return) SetupMockExitCode(code int) *Return {
	r.exitCode = code
	return r
}

func (r *Return) SetupMockStdout(stdout string) *Return {
	r.stdout = stdout
	return r
}

func (r *Return) SetupMockStderr(stderr string) *Return {
	r.stderr = stderr
	return r
}

func (r *Return) SetupMockDuration(duration time.Duration) *Return {
	r.duration = duration
	return r
}

func (r *Return) SetupMockExitErr(err string) *Return {
	r.exitErr = fmt.Errorf("%v", err)
	return r
}

func (r *Return) Error() error {
	if r.exitErr == nil {
		return nil
	}
	return fmt.Errorf("%v", strings.Join(r.Output(), ";"))
}

func (r *Return) Stdout() string {
	return r.stdout
}

func (r *Return) Stderr() string {
	return r.stderr
}

func (r *Return) Command() string {
	return r.command
}

func (r *Return) Output() []string {
	outs := []string{}
	if r.stdout != "" {
		outs = append(outs, r.stdout)
	}
	if r.stderr != "" {
		outs = append(outs, r.stderr)
	}
	if r.exitErr != nil {
		outs = append(outs, fmt.Sprintf("%v", r.exitErr))
	}
	return outs
}

func (r *Return) ExitCode() int {
	return r.exitCode
}

func (r *Return) String() string {
	msg := []string{}
	if r.exitCode != 0 && r.exitCode != -1 {
		msg = append(msg, fmt.Sprintf("ExitCode: %v", r.exitCode))
	}
	if r.exitErr != nil {
		msg = append(msg, fmt.Sprintf("ExitErr: %v", r.exitErr))
	}
	if r.stderr != "" {
		msg = append(msg, fmt.Sprintf("Stderr: %v", r.stderr))
	}
	if r.stdout != "" {
		msg = append(msg, fmt.Sprintf("Stdout: %v", r.stdout))
	}
	return strings.Join(msg, ";")
}

func (r *Return) IsSucceeded() bool {
	return r.exitErr == nil
}

func (r *Return) Duration() time.Duration {
	return r.duration
}

type shell struct {
	logger   logr.Logger
	command  []string
	retry    int
	timeout  int
	dir      string
	chroot   string
	envs     []string
	noLogger bool
	noShell  bool
	ctx      context.Context
}

func New() Shell {
	l := log.GetLogger().WithName("shell")
	return &shell{logger: l, retry: 1, envs: []string{}}
}

func (s *shell) Command(cmd ...string) Shell {
	s.command = cmd
	return s
}

func (s *shell) Context(ctx context.Context) Shell {
	s.ctx = ctx
	return s
}

func (s *shell) Retry(count int) Shell {
	if count > 1 {
		s.retry = count
	}
	return s
}

func (s *shell) Timeout(seconds int) Shell {
	if seconds > 0 {
		s.timeout = seconds
	}
	return s
}

func (s *shell) Dir(dir string) Shell {
	if dir != "" {
		s.dir = dir
	}
	return s
}

func (s *shell) Chroot(dir string) Shell {
	if dir != "" {
		s.chroot = dir
	}
	return s
}

func (s *shell) NoLogger() Shell {
	s.noLogger = true
	return s
}

func (s *shell) Env(envs ...string) Shell {
	s.envs = append(s.envs, envs...)
	return s
}

func (s *shell) NoShell() Shell {
	s.noShell = true
	return s
}

func (s *shell) SetupRunFn(fn func() *Return) Shell {
	return s
}

func (s *shell) Run() *Return {
	cmd := []string{}
	if s.chroot != "" {
		cmd = append(cmd, "chroot", s.chroot)
	}
	cmd = append(cmd, s.command...)
	r := &Return{
		command:  strings.Join(cmd, " "),
		exitCode: -1,
	}
	for i := 0; i < s.retry; i++ {
		tr := &Return{
			command:  strings.Join(cmd, " "),
			exitCode: -1,
		}
		s.run(cmd, tr)
		if tr.IsSucceeded() {
			return tr
		}
		r = tr
	}
	return r
}
func (s *shell) run(cmds []string, r *Return) {
	s.logger.V(5).Info("start to run command", "command", r.command)
	start := time.Now()
	defer func() {
		if !s.noLogger {
			s.logger.V(5).Info("run command finished", "command", r.command, "exitCode", r.exitCode, "duration", r.duration, "output", strings.Join(r.Output(), "\n"))
		}
	}()
	defer func() {
		r.duration = time.Since(start)
	}()

	ctx := context.Background()
	if s.ctx != nil {
		ctx = s.ctx
	}

	var cancel context.CancelFunc
	if s.timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(s.timeout)*time.Second)
	} else if s.ctx == nil {
		// Ensure we have a cancel for cleanup even without timeout
		ctx, cancel = context.WithCancel(ctx)
	}

	// Always defer cancel to ensure cleanup
	defer func() {
		if cancel != nil {
			cancel()
		}
	}()

	var stdout, stderr bytes.Buffer
	var cmd *exec.Cmd

	if s.noShell {
		cmd = exec.CommandContext(ctx, cmds[0], cmds[1:]...)
	} else {
		command := strings.Join(cmds, " ")
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if s.dir != "" {
		cmd.Dir = s.dir
	}
	if len(s.envs) != 0 {
		cmd.Env = s.envs
	}

	// Create a separate process group for easier termination of the entire group later.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
		Pgid:    0,
	}

	if err := cmd.Start(); err != nil {
		r.exitErr = err
		r.stdout = stdout.String()
		r.stderr = stderr.String()
		return
	}

	// Wait in a goroutine so we can respect context cancellation
	waitDone := make(chan struct{})
	go func() {
		defer close(waitDone)
		if err := cmd.Wait(); err != nil {
			r.exitErr = err
			if exitErr, ok := err.(*exec.ExitError); ok {
				r.exitCode = exitErr.ExitCode()
			}
		} else {
			r.exitCode = 0
		}
	}()

	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-waitDone:
				return
			case <-ticker.C:
				duration := time.Since(start)
				pid := -1
				if cmd.Process != nil {
					pid = cmd.Process.Pid
				}
				s.logger.Info("command is still running",
					"command", r.command,
					"elapsed", duration.String(),
					"pid", pid)
			}
		}
	}()

	select {
	case <-waitDone:
		// Normal finish

	case <-ctx.Done():
		// Timeout or parent context canceled
		// Kill the entire process group
		if cmd.Process != nil {
			// Negative PID means "process group"
			err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			if err != nil {
				s.logger.Error(err, "failed to kill process group", "command", r.command, "pid", cmd.Process.Pid)
			}
		}
		<-waitDone // Wait for Wait() to return after SIGKILL
		r.exitErr = fmt.Errorf("exec command timeout: %v", ErrExecCommandTimeout)
	}

	r.stdout = stdout.String()
	r.stderr = stderr.String()

	// Optional: refine timeout error message
	if r.exitErr != nil && strings.Contains(r.exitErr.Error(), "signal: killed") {
		r.exitErr = fmt.Errorf("exec command timeout: %v", ErrExecCommandTimeout)
	}
}
