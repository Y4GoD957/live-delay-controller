//go:build !windows

package main

import (
	"errors"
	"time"
)

var errUnsupported = errors.New("resource monitoring is only implemented on Windows")

func processUsage(int) (usage, error)      { return usage{}, errUnsupported }
func systemMemory() (system, error)        { return system{}, errUnsupported }
func freeDiskMB(string) (float64, error)   { return 0, errUnsupported }
func descendants(pid int) []int            { return []int{pid} }
func killChildrenOnExit() error            { return errUnsupported }
func streamingPrograms() ([]string, error) { return nil, errUnsupported }

func processorTimes() (time.Duration, time.Duration, error) { return 0, 0, errUnsupported }
func keepAwake() (func(), error)                            { return nil, errUnsupported }
