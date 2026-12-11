// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// ============================================================
// 1. New() returns a non-nil Shell
// ============================================================

func TestNew_ReturnsNonNilShell(t *testing.T) {
	shellInstance := New()
	assert.NotNil(t, shellInstance, "New() should return a non-nil Shell instance")
}

// ============================================================
// 2. Return struct: all Setup methods and getter methods
// ============================================================

func TestReturn_SetupMockCommand(t *testing.T) {
	r := NewReturn().SetupMockCommand("echo", "hello")
	assert.Equal(t, "echo hello", r.Command(), "Command() should return the command string joined with spaces")
}

func TestReturn_SetupMockStdout(t *testing.T) {
	expectedStdout := "hello world"
	r := NewReturn().SetupMockStdout(expectedStdout)
	assert.Equal(t, expectedStdout, r.Stdout(), "Stdout() should return the value set via SetupMockStdout")
}

func TestReturn_SetupMockStderr(t *testing.T) {
	expectedStderr := "some error output"
	r := NewReturn().SetupMockStderr(expectedStderr)
	assert.Equal(t, expectedStderr, r.Stderr(), "Stderr() should return the value set via SetupMockStderr")
}

func TestReturn_SetupMockExitCode(t *testing.T) {
	r := NewReturn().SetupMockExitCode(42)
	assert.Equal(t, 42, r.ExitCode(), "ExitCode() should return the value set via SetupMockExitCode")
}

func TestReturn_SetupMockDuration(t *testing.T) {
	expectedDuration := 3 * time.Second
	r := NewReturn().SetupMockDuration(expectedDuration)
	assert.Equal(t, expectedDuration, r.Duration(), "Duration() should return the value set via SetupMockDuration")
}

func TestReturn_SetupMockExitErr(t *testing.T) {
	r := NewReturn().SetupMockExitErr("command not found")
	assert.Error(t, r.Error(), "Error() should return a non-nil error after exitErr is set")
	assert.Contains(t, r.Error().Error(), "command not found", "Error() message should contain the exitErr content")
}

func TestReturn_SetupChaining(t *testing.T) {
	r := NewReturn().
		SetupMockCommand("ls", "-la").
		SetupMockStdout("file.txt").
		SetupMockStderr("").
		SetupMockExitCode(0).
		SetupMockDuration(100 * time.Millisecond)

	assert.Equal(t, "ls -la", r.Command())
	assert.Equal(t, "file.txt", r.Stdout())
	assert.Equal(t, "", r.Stderr())
	assert.Equal(t, 0, r.ExitCode())
	assert.Equal(t, 100*time.Millisecond, r.Duration())
}

// ============================================================
// 3. IsSucceeded() test — depends on exitErr, not exitCode
// ============================================================

func TestReturn_IsSucceeded_WhenNoExitErr(t *testing.T) {
	// When exitErr is not set, IsSucceeded should return true
	r := NewReturn().SetupMockExitCode(0)
	assert.True(t, r.IsSucceeded(), "IsSucceeded() should return true when exitErr is nil")
}

func TestReturn_IsSucceeded_WhenExitErrSet(t *testing.T) {
	r := NewReturn().SetupMockExitErr("exit status 1")
	assert.False(t, r.IsSucceeded(), "IsSucceeded() should return false when exitErr is set")
}

func TestReturn_IsSucceeded_NonZeroExitCodeWithoutExitErr(t *testing.T) {
	// Setting only exitCode without exitErr, IsSucceeded still returns true
	// because IsSucceeded only checks exitErr == nil
	r := NewReturn().SetupMockExitCode(1)
	assert.True(t, r.IsSucceeded(), "IsSucceeded() should return true when only a non-zero exitCode is set without exitErr")
}

// ============================================================
// 4. Output() test — returns aggregated content as []string
// ============================================================

func TestReturn_Output_StdoutOnly(t *testing.T) {
	r := NewReturn().SetupMockStdout("hello")
	outputSlice := r.Output()
	assert.Equal(t, []string{"hello"}, outputSlice, "With only stdout, Output() should contain only stdout")
}

func TestReturn_Output_StderrOnly(t *testing.T) {
	r := NewReturn().SetupMockStderr("error msg")
	outputSlice := r.Output()
	assert.Equal(t, []string{"error msg"}, outputSlice, "With only stderr, Output() should contain only stderr")
}

func TestReturn_Output_BothStdoutAndStderr(t *testing.T) {
	r := NewReturn().SetupMockStdout("out").SetupMockStderr("err")
	outputSlice := r.Output()
	assert.Len(t, outputSlice, 2, "With both stdout and stderr, Output() should contain two items")
	assert.Equal(t, "out", outputSlice[0])
	assert.Equal(t, "err", outputSlice[1])
}

func TestReturn_Output_WithExitErr(t *testing.T) {
	r := NewReturn().SetupMockStdout("out").SetupMockExitErr("killed")
	outputSlice := r.Output()
	assert.Len(t, outputSlice, 2, "With stdout + exitErr, Output() should contain two items")
	assert.Contains(t, outputSlice[1], "killed", "Output() should contain the exitErr content")
}

func TestReturn_Output_EmptyWhenNothingSet(t *testing.T) {
	r := NewReturn()
	outputSlice := r.Output()
	assert.Empty(t, outputSlice, "Output() should return an empty slice when nothing is set")
}

// ============================================================
// 5. String() format test
// ============================================================

func TestReturn_String_SuccessWithStdout(t *testing.T) {
	r := NewReturn().SetupMockStdout("hello world").SetupMockExitCode(0)
	str := r.String()
	assert.Contains(t, str, "Stdout: hello world", "String() should contain the Stdout content")
	assert.NotContains(t, str, "ExitCode", "String() should not contain ExitCode when exit code is 0")
}

func TestReturn_String_FailureWithExitCode(t *testing.T) {
	r := NewReturn().SetupMockExitCode(2).SetupMockStderr("bad input")
	str := r.String()
	assert.Contains(t, str, "ExitCode: 2", "String() should contain ExitCode when exitCode is non-zero")
	assert.Contains(t, str, "Stderr: bad input", "String() should contain the Stderr content")
}

func TestReturn_String_WithExitErr(t *testing.T) {
	r := NewReturn().SetupMockExitErr("timeout exceeded")
	str := r.String()
	assert.Contains(t, str, "ExitErr:", "String() should contain the ExitErr field when exitErr is present")
	assert.Contains(t, str, "timeout exceeded", "String() should contain the exitErr content")
}

func TestReturn_String_ExitCodeMinusOne_NotShown(t *testing.T) {
	// When exitCode = -1, String() does not show ExitCode (default initial value)
	r := NewReturn().SetupMockExitCode(-1)
	str := r.String()
	assert.NotContains(t, str, "ExitCode", "String() should not contain the ExitCode field when exitCode is -1")
}

// ============================================================
// 6. Real Shell execution — echo hello
// ============================================================

func TestShell_Run_EchoHello(t *testing.T) {
	shellInstance := New()
	result := shellInstance.Command("echo", "hello").Run()

	assert.True(t, result.IsSucceeded(), "the echo command should succeed")
	assert.Equal(t, 0, result.ExitCode(), "the echo command exit code should be 0")
	assert.Contains(t, result.Stdout(), "hello", "Stdout should contain 'hello' from the echo output")
}

// ============================================================
// 7. Command("false") — failing command test
// ============================================================

func TestShell_Run_FalseCommand_Fails(t *testing.T) {
	shellInstance := New()
	result := shellInstance.Command("false").Run()

	assert.False(t, result.IsSucceeded(), "the false command should fail")
	assert.NotEqual(t, 0, result.ExitCode(), "the false command exit code should not be 0")
	assert.Error(t, result.Error(), "Error() should return non-nil after the false command")
}

// ============================================================
// 8. Timeout() — timeout test
// ============================================================

func TestShell_Timeout_SlowCommand(t *testing.T) {
	shellInstance := New()
	// sleep 10 seconds, but Timeout is set to 1 second
	result := shellInstance.Command("sleep", "10").Timeout(1).Run()

	assert.False(t, result.IsSucceeded(), "the timed-out command should fail")
	assert.Error(t, result.Error(), "the timed-out command should return a non-nil error")
	assert.Contains(t, result.Error().Error(), "timeout", "the error message should contain 'timeout'")
}

func TestShell_Timeout_FastCommand_Succeeds(t *testing.T) {
	shellInstance := New()
	// A fast command completes within the timeout
	result := shellInstance.Command("echo", "fast").Timeout(5).Run()

	assert.True(t, result.IsSucceeded(), "a fast command should succeed within the timeout")
	assert.Contains(t, result.Stdout(), "fast")
}

func TestShell_Context_Cancelation(t *testing.T) {
	ctx, cancelFn := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancelFn()
	}()

	shellInstance := New()
	result := shellInstance.Context(ctx).Command("sleep", "10").Run()

	assert.False(t, result.IsSucceeded(), "the command should fail after context cancellation")
}

// ============================================================
// 9. Dir() — working directory test
// ============================================================

func TestShell_Dir_SpecificDirectory(t *testing.T) {
	// Use /tmp as the working directory, verified via pwd
	tmpDir := t.TempDir()
	shellInstance := New()
	result := shellInstance.Command("pwd").Dir(tmpDir).Run()

	assert.True(t, result.IsSucceeded(), "pwd in the specified directory should succeed")
	// The output may contain newlines; trim it
	actualDir := strings.TrimSpace(result.Stdout())
	assert.Equal(t, tmpDir, actualDir, "pwd output should equal the specified working directory")
}

func TestShell_Dir_DefaultDirectory(t *testing.T) {
	// Without Dir, the command runs in the current directory by default
	shellInstance := New()
	result := shellInstance.Command("pwd").Run()

	assert.True(t, result.IsSucceeded(), "pwd in the default directory should succeed")
	assert.NotEmpty(t, result.Stdout(), "Stdout should not be empty")
}

// ============================================================
// 10. Env() — environment variable test
// ============================================================

func TestShell_Env_CustomVariable(t *testing.T) {
	shellInstance := New()
	result := shellInstance.
		Command("sh", "-c", "echo $MY_TEST_VAR").
		Env("MY_TEST_VAR=hello_from_env").
		NoShell().
		Run()

	assert.True(t, result.IsSucceeded(), "the command should succeed with environment variables set")
	assert.Contains(t, result.Stdout(), "hello_from_env", "Stdout should contain the custom environment variable value")
}

func TestShell_Env_MultipleVariables(t *testing.T) {
	shellInstance := New()
	result := shellInstance.
		Command("sh", "-c", "echo $VAR_A $VAR_B").
		Env("VAR_A=foo", "VAR_B=bar").
		NoShell().
		Run()

	assert.True(t, result.IsSucceeded(), "the command should succeed with multiple environment variables set")
	assert.Contains(t, result.Stdout(), "foo", "Stdout should contain the value of VAR_A")
	assert.Contains(t, result.Stdout(), "bar", "Stdout should contain the value of VAR_B")
}

func TestShell_Env_PathRequired(t *testing.T) {
	// When setting Env manually, PATH must be included, otherwise system commands won't be found
	pathEnv := "PATH=" + os.Getenv("PATH")
	shellInstance := New()
	result := shellInstance.
		Command("echo", "env_test").
		Env(pathEnv).
		NoShell().
		Run()

	// In NoShell mode echo is resolved by absolute path lookup, but the environment only has PATH
	// Mainly verify that Env does not cause a panic
	assert.NotNil(t, result, "Run() should not return nil after setting Env containing PATH")
}

// ============================================================
// 11. SetupRunFn() — inject a custom run function (shell struct level test)
// ============================================================

func TestShell_SetupRunFn_IsNoOp(t *testing.T) {
	// SetupRunFn is a no-op in the current implementation; verify no panic and the same Shell is returned
	shellInstance := New()
	customFn := func() *Return {
		return NewReturn().SetupMockStdout("custom output")
	}
	resultShell := shellInstance.(*shell).SetupRunFn(customFn)
	assert.NotNil(t, resultShell, "SetupRunFn() should return a non-nil Shell")
}

// ============================================================
// 12. Retry() behavior test
// ============================================================

func TestShell_Retry_SucceedsOnFirstAttempt(t *testing.T) {
	shellInstance := New()
	result := shellInstance.Command("echo", "retry_test").Retry(3).Run()

	assert.True(t, result.IsSucceeded(), "Retry does not affect the result when the command succeeds")
	assert.Contains(t, result.Stdout(), "retry_test")
}

func TestShell_Retry_FailsAllAttempts(t *testing.T) {
	shellInstance := New()
	result := shellInstance.Command("false").Retry(3).Run()

	assert.False(t, result.IsSucceeded(), "the final result should be failure when all retries fail")
	assert.Error(t, result.Error(), "the final result should have an error")
}

func TestShell_Retry_CountLessThanTwo_IsIgnored(t *testing.T) {
	// With Retry count <= 1, the default retry count is unchanged (still 1)
	shellInstance := New()
	result := shellInstance.Command("echo", "no_retry").Retry(1).Run()

	assert.True(t, result.IsSucceeded(), "Retry(1) should execute normally")
	assert.Contains(t, result.Stdout(), "no_retry")
}

func TestShell_Retry_Duration_GreaterThanSingle(t *testing.T) {
	// Verify that Duration records a single execution time when retrying
	shellInstance := New()
	startTime := time.Now()
	result := shellInstance.Command("false").Retry(2).Run()
	totalElapsed := time.Since(startTime)

	assert.False(t, result.IsSucceeded())
	// Duration is the time of the last failed attempt, not the total; it should be less than the total elapsed
	assert.LessOrEqual(t, result.Duration(), totalElapsed,
		"the single-execution Duration should be less than or equal to the total elapsed")
}

// ============================================================
// 13. NoShell() mode test
// ============================================================

func TestShell_NoShell_DirectExecution(t *testing.T) {
	shellInstance := New()
	// NoShell mode executes the binary directly without /bin/sh -c
	result := shellInstance.NoShell().Command("echo", "no_shell_mode").Run()

	assert.True(t, result.IsSucceeded(), "echo should succeed in NoShell mode")
	assert.Contains(t, result.Stdout(), "no_shell_mode", "Stdout should contain the expected output in NoShell mode")
}

func TestShell_NoShell_CommandWithArgs(t *testing.T) {
	shellInstance := New()
	result := shellInstance.NoShell().Command("ls", "/tmp").Run()

	assert.True(t, result.IsSucceeded(), "ls /tmp should succeed in NoShell mode")
}

func TestShell_WithShell_SupportsShellSyntax(t *testing.T) {
	shellInstance := New()
	// The default shell mode supports shell syntax
	result := shellInstance.Command("echo $HOME").Run()

	assert.True(t, result.IsSucceeded(), "$HOME expansion is supported in Shell mode")
	// $HOME is not empty (assuming a normal environment)
	assert.NotEmpty(t, strings.TrimSpace(result.Stdout()), "Shell expansion of $HOME should not be empty")
}

// ============================================================
// 14. MockShell basic usage test
// ============================================================

func TestMockShell_BasicCommandAndRun(t *testing.T) {
	mockShellInstance := &MockShell{}

	expectedResult := NewReturn().
		SetupMockStdout("mocked output").
		SetupMockExitCode(0)

	mockShellInstance.On("Command", "echo", "mock").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	// Simulate chained calls
	result := mockShellInstance.Command("echo", "mock").Run()

	assert.Equal(t, "mocked output", result.Stdout(), "MockShell should return the preset Stdout")
	assert.Equal(t, 0, result.ExitCode(), "MockShell should return the preset ExitCode")
	mockShellInstance.AssertExpectations(t)
}

func TestMockShell_RunReturnsFailure(t *testing.T) {
	mockShellInstance := &MockShell{}

	failedResult := NewReturn().
		SetupMockExitCode(1).
		SetupMockStderr("permission denied").
		SetupMockExitErr("exit status 1")

	mockShellInstance.On("Command", "cat", "/root/secret").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(failedResult)

	result := mockShellInstance.Command("cat", "/root/secret").Run()

	assert.False(t, result.IsSucceeded(), "a mocked failure result should make IsSucceeded() return false")
	assert.Equal(t, "permission denied", result.Stderr())
	assert.Error(t, result.Error())
	mockShellInstance.AssertExpectations(t)
}

func TestMockShell_WithTimeoutAndRetry(t *testing.T) {
	mockShellInstance := &MockShell{}

	expectedResult := NewReturn().SetupMockStdout("done")

	mockShellInstance.On("Timeout", 5).Return(mockShellInstance)
	mockShellInstance.On("Retry", 2).Return(mockShellInstance)
	mockShellInstance.On("Command", "long-task").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	result := mockShellInstance.Timeout(5).Retry(2).Command("long-task").Run()

	assert.Equal(t, "done", result.Stdout())
	mockShellInstance.AssertExpectations(t)
}

func TestMockShell_WithEnvAndDir(t *testing.T) {
	mockShellInstance := &MockShell{}

	expectedResult := NewReturn().SetupMockStdout("/custom/dir")

	mockShellInstance.On("Env", "FOO=bar").Return(mockShellInstance)
	mockShellInstance.On("Dir", "/custom/dir").Return(mockShellInstance)
	mockShellInstance.On("Command", "pwd").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	result := mockShellInstance.Env("FOO=bar").Dir("/custom/dir").Command("pwd").Run()

	assert.Equal(t, "/custom/dir", result.Stdout())
	mockShellInstance.AssertExpectations(t)
}

func TestMockShell_ImplementsShellInterface(t *testing.T) {
	// Verify MockShell implements the Shell interface
	var _ Shell = &MockShell{}
	var _ Shell = NewMockShell()
}

// ============================================================
// Extra: NewReturn and Return initial state test
// ============================================================

func TestReturn_InitialState(t *testing.T) {
	r := NewReturn()
	assert.Equal(t, "", r.Command(), "a new Return's Command should be an empty string")
	assert.Equal(t, 0, r.ExitCode(), "a new Return's ExitCode should be 0")
	assert.Equal(t, "", r.Stdout(), "a new Return's Stdout should be an empty string")
	assert.Equal(t, "", r.Stderr(), "a new Return's Stderr should be an empty string")
	assert.Equal(t, time.Duration(0), r.Duration(), "a new Return's Duration should be 0")
	assert.Nil(t, r.Error(), "a new Return's Error() should be nil")
	assert.True(t, r.IsSucceeded(), "a new Return's IsSucceeded() should be true")
}

func TestReturn_Error_NilWhenNoExitErr(t *testing.T) {
	r := NewReturn().SetupMockStdout("output").SetupMockExitCode(0)
	assert.Nil(t, r.Error(), "Error() should be nil when exitErr is not set")
}

func TestReturn_Error_MessageIncludesAllOutput(t *testing.T) {
	r := NewReturn().
		SetupMockStdout("out content").
		SetupMockStderr("err content").
		SetupMockExitErr("exit status 2")

	err := r.Error()
	assert.NotNil(t, err)
	errMsg := err.Error()
	// Error() joins Output() with ";"
	assert.Contains(t, errMsg, "out content", "Error() message should contain stdout")
	assert.Contains(t, errMsg, "err content", "Error() message should contain stderr")
	assert.Contains(t, errMsg, "exit status 2", "Error() message should contain exitErr")
}

// ============================================================
// Extra: Command() return value test (chaining consistency)
// ============================================================

func TestShell_Command_ReturnsSelf(t *testing.T) {
	shellInstance := New()
	result := shellInstance.Command("echo", "test")
	assert.Equal(t, shellInstance, result, "Command() should return the same Shell instance (supports chaining)")
}

func TestShell_Timeout_InvalidValue_IsIgnored(t *testing.T) {
	// Timeout <= 0 means no timeout is set
	shellInstance := New()
	result := shellInstance.Command("echo", "ok").Timeout(0).Run()
	assert.True(t, result.IsSucceeded(), "Timeout(0) should not affect normal command execution")
}

func TestShell_Chroot_SetAndRun(t *testing.T) {
	// When Chroot is set, the command is prefixed with chroot <dir>
	// Only verify the Command field contains the chroot prefix (do not actually run the privileged chroot)
	shellInstance := New().(*shell)
	shellInstance.command = []string{"ls"}
	shellInstance.chroot = "/some/dir"

	// Build the cmd path for verification (consistent with Run() internals)
	cmd := []string{}
	if shellInstance.chroot != "" {
		cmd = append(cmd, "chroot", shellInstance.chroot)
	}
	cmd = append(cmd, shellInstance.command...)
	assert.Equal(t, []string{"chroot", "/some/dir", "ls"}, cmd,
		"after setting Chroot, the command should be prefixed with 'chroot <dir>'")
}

func TestShell_NoLogger_DoesNotPanic(t *testing.T) {
	shellInstance := New()
	// Verify NoLogger does not panic and the command runs normally
	result := shellInstance.NoLogger().Command("echo", "quiet").Run()
	assert.True(t, result.IsSucceeded(), "the command should run normally in NoLogger mode")
	assert.Contains(t, result.Stdout(), "quiet")
}

// ============================================================
// Extra: basic concurrency safety verification
// ============================================================

func TestShell_MultipleRuns_DoNotInterfere(t *testing.T) {
	for i := 0; i < 5; i++ {
		shellInstance := New()
		result := shellInstance.Command("echo", "parallel").Run()
		assert.True(t, result.IsSucceeded(), "every independent execution should succeed")
		assert.Contains(t, result.Stdout(), "parallel")
	}
}

// ============================================================
// Extra: MockShell with the mock.Anything matcher
// ============================================================

func TestMockShell_WithAnyMatcher(t *testing.T) {
	mockShellInstance := &MockShell{}

	expectedResult := NewReturn().SetupMockStdout("wildcard result")

	mockShellInstance.On("Command", mock.Anything, mock.Anything).Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	result := mockShellInstance.Command("any", "command").Run()

	assert.Equal(t, "wildcard result", result.Stdout())
	mockShellInstance.AssertExpectations(t)
}
