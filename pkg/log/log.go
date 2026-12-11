// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"flag"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/go-logr/logr"
	"k8s.io/klog/v2"
	"k8s.io/klog/v2/textlogger"
)

var logOnce sync.Once

var _log_file *os.File

type Logger struct {
	defaultLogLevel *string
	fs              *flag.FlagSet
	config          *textlogger.Config
	logger          *logr.Logger
}

func Close() {
	if _log_file != nil {
		_log_file.Close()
	}
}

func init() {
	GetLogger()
}

var _logger *Logger

func initLogFile() error {
	file := os.Getenv("DEBUG_LOG_FILE")
	if file != "" {
		if err := os.MkdirAll(path.Dir(file), 0755); err != nil {
			return fmt.Errorf("failed to create directory %v: %v", path.Dir(file), err)
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return fmt.Errorf("failed to open log file: %v", err)
		}
		_log_file = f
	}
	return nil
}

func NewLogger(loglevel string, filePath string) (*logr.Logger, error) {
	var logFile *os.File
	if filePath != "" {
		if err := os.MkdirAll(path.Dir(filePath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory %v: %v", path.Dir(filePath), err)
		}
		f, err := os.OpenFile(filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return nil, fmt.Errorf("failed to open log file: %v", err)
		}
		logFile = f
	}
	options := []textlogger.ConfigOption{}
	if logFile != nil {
		options = append(options, textlogger.Output(logFile))
	}
	fs := flag.NewFlagSet("logger", flag.PanicOnError)
	config := textlogger.NewConfig(options...)
	config.AddFlags(fs)
	if loglevel != "" {
		config.Verbosity().Set(loglevel)
	}
	logger := textlogger.NewLogger(config)
	klog.SetLogger(logger)
	return &logger, nil
}

func GetLogger() *logr.Logger {
	options := []textlogger.ConfigOption{}
	logOnce.Do(func() {
		if err := initLogFile(); err != nil {
			fmt.Println(err)
		}
		if _log_file != nil {
			options = append(options, textlogger.Output(_log_file))
		}
		fs := flag.NewFlagSet("logger", flag.PanicOnError)
		config := textlogger.NewConfig(options...)
		config.AddFlags(fs)
		if os.Getenv("DEBUG_LOG_LEVEL") != "" {
			config.Verbosity().Set(os.Getenv("DEBUG_LOG_LEVEL"))
		}
		logger := textlogger.NewLogger(config)
		klog.SetLogger(logger)
		_logger = &Logger{
			fs:     fs,
			config: config,
			logger: &logger,
		}
	})
	return _logger.logger
}

func SetLogLevel(level string) {
	level = strings.Trim(strings.Trim(level, "\n"), " ")
	oldLevel := _logger.config.Verbosity().String()
	if _logger.defaultLogLevel == nil && oldLevel != "" {
		_logger.defaultLogLevel = &oldLevel
	}
	if err := _logger.config.Verbosity().Set(level); err != nil {
		_logger.logger.Error(err, "set log level failed")
	} else {
		_logger.logger.V(3).Info("update current log level", "old", oldLevel, "new", level)
	}
}

func GetLogLevel() string {
	return _logger.config.Verbosity().String()
}

func ResetLogLevel() {
	if _logger.defaultLogLevel != nil {
		_logger.config.Verbosity().Set(*_logger.defaultLogLevel)
		_logger.logger.Info("reset log level", "default", *_logger.defaultLogLevel)
	}
}

func GetFlagSet() *flag.FlagSet {
	return _logger.fs
}
