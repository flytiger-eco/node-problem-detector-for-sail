// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import "time"

// Schedule defines the execution timing for a detection item.
type Schedule struct {
	// InitialDelaySeconds is the seconds to wait before first execution.
	// 0 means no delay, execute from the start.
	InitialDelaySeconds uint64
	// Interval is the number of ticks between executions.
	// 1 means every tick, N means once every N ticks.
	Interval uint64
}

// DefaultSchedule is a schedule with no delay, executing every tick.
var DefaultSchedule = Schedule{InitialDelaySeconds: 0, Interval: 1}

// CheckItemScheduler tracks tick state and determines whether each checking item should run.
// Each checker creates its own CheckItemScheduler and registers item schedules via Register.
type CheckItemScheduler struct {
	tick                uint64
	startTime           time.Time
	initialDelaySeconds uint64
	schedules           map[string]Schedule
}

// NewCheckItemScheduler creates a CheckItemScheduler with a global initial delay in seconds.
func NewCheckItemScheduler(initialDelaySeconds uint64) *CheckItemScheduler {
	return &CheckItemScheduler{
		startTime:           time.Now(),
		initialDelaySeconds: initialDelaySeconds,
		schedules:           make(map[string]Schedule),
	}
}

// Register adds a schedule for the given detection item name.
func (s *CheckItemScheduler) Register(name string, sched Schedule) {
	s.schedules[name] = sched
}

// Tick increments the internal counter. Must be called once per checker execution cycle.
func (s *CheckItemScheduler) Tick() {
	s.tick++
}

// ShouldRun returns true if the given item should execute this tick.
func (s *CheckItemScheduler) ShouldRun(name string) bool {
	sched, ok := s.schedules[name]
	if !ok {
		sched = DefaultSchedule
	}

	// Check initial delay (seconds): global + per-item
	totalDelaySec := s.initialDelaySeconds + sched.InitialDelaySeconds
	if totalDelaySec > 0 && time.Since(s.startTime) < time.Duration(totalDelaySec)*time.Second {
		return false
	}

	// No delay items execute on first tick (full execution on startup)
	if totalDelaySec == 0 && s.tick == 1 {
		return true
	}

	// Check interval based on tick count
	if sched.Interval <= 1 {
		return true
	}
	return s.tick%sched.Interval == 0
}
