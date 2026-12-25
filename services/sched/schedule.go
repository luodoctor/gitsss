// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package sched

import (
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// parsers accept the classic five field form and the six field form with seconds.
var parsers = []cron.Parser{
	cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor),
	cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow),
}

// NextRun returns the first fire time strictly after from.
func NextRun(spec string, from time.Time) (time.Time, error) {
	sched, err := Parse(spec)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(from), nil
}

// Parse validates a schedule, accepting standard cron plus @every/@daily style descriptors.
func Parse(spec string) (cron.Schedule, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("schedule is empty")
	}
	var lastErr error
	for _, p := range parsers {
		sched, err := p.Parse(spec)
		if err == nil {
			return sched, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("invalid schedule %q: %w", spec, lastErr)
}
