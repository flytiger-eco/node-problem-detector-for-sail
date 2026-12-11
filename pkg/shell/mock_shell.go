// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockShell is a mock implementation of the Shell interface
type MockShell struct {
	mock.Mock
}

func NewMockShell() Shell {
	return &MockShell{}
}

func (m *MockShell) Context(ctx context.Context) Shell {
	m.Called(ctx)
	return m
}

// Implementation of each method
func (m *MockShell) Command(cmd ...string) Shell {
	args := make([]interface{}, len(cmd))
	for i, v := range cmd {
		args[i] = v
	}
	m.Called(args...)
	return m // return itself to support chaining
}

func (m *MockShell) Retry(count int) Shell {
	m.Called(count)
	return m
}

func (m *MockShell) Timeout(seconds int) Shell {
	m.Called(seconds)
	return m
}

func (m *MockShell) Dir(dir string) Shell {
	m.Called(dir)
	return m
}

func (m *MockShell) NoLogger() Shell {
	m.Called()
	return m
}
func (m *MockShell) NoShell() Shell {
	m.Called()
	return m
}

func (m *MockShell) Chroot(dir string) Shell {
	m.Called(dir)
	return m
}

func (m *MockShell) Env(envs ...string) Shell {
	args := make([]interface{}, len(envs))
	for i, v := range envs {
		args[i] = v
	}
	m.Called(args...)
	return m
}

func (m *MockShell) Run() *Return {
	args := m.Called()
	return args.Get(0).(*Return)
}
