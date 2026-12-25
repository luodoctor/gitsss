// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

// Package sched drives the distributed schedule center. Executors pull work over
// the regular HTTP port, so no extra listener is opened.
package sched

import (
	"context"
	"slices"
	"strings"
	"time"

	models_sched "github.com/neko233-com/gitsss/models/sched"
	"github.com/neko233-com/gitsss/modules/graceful"
	"github.com/neko233-com/gitsss/modules/log"
	"github.com/neko233-com/gitsss/modules/process"
	"github.com/neko233-com/gitsss/modules/setting"
	"github.com/neko233-com/gitsss/modules/timeutil"
)

const (
	TickInterval      = 5 * time.Second
	HeartbeatWindow   = 90 * time.Second
	MaxOutputBytes    = 64 * 1024
	DefaultTimeoutSec = 1800
)

// Init starts the dispatcher loop inside the graceful shutdown context. Turn it
// off with [scheduler] ENABLED = false on every instance but one in a shared DB.
func Init(original context.Context) {
	if !setting.Scheduler.Enabled {
		log.Info("Scheduler: disabled by configuration")
		return
	}
	ctx, _, finished := process.GetManager().AddTypedContext(graceful.GetManager().ShutdownContext(), "Service: Scheduler", process.SystemProcessType, true)
	go func() {
		defer finished()
		Tick(ctx, time.Now())
		ticker := time.NewTicker(TickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				Tick(ctx, now)
			}
		}
	}()
}

// Tick enqueues due jobs once, then retires runs that overran their timeout.
func Tick(ctx context.Context, now time.Time) {
	EnqueueDueJobs(ctx, now)
	if _, err := models_sched.CancelPendingCronRuns(ctx, now); err != nil {
		log.Error("Scheduler: cancel queued runs of paused jobs: %v", err)
	}
	if _, err := models_sched.ExpireStaleRuns(ctx, now); err != nil {
		log.Error("Scheduler: expire stale runs: %v", err)
	}
}

// EnqueueDueJobs creates one pending run per due job and advances its next run.
func EnqueueDueJobs(ctx context.Context, now time.Time) int {
	jobs, err := models_sched.ListDueJobs(ctx, now)
	if err != nil {
		log.Error("Scheduler: list due jobs: %v", err)
		return 0
	}
	created := 0
	for _, job := range jobs {
		next, err := NextRun(job.Schedule, now)
		if err != nil {
			log.Error("Scheduler: job %q has invalid schedule %q: %v", job.Name, job.Schedule, err)
			job.Enabled = false
			job.NextRunUnix = 0
			_ = models_sched.UpdateJobSchedule(ctx, job)
			continue
		}
		run := &models_sched.Run{
			JobID:      job.ID,
			Trigger:    models_sched.TriggerCron,
			Status:     models_sched.RunStatusPending,
			Params:     job.Params,
			QueuedUnix: timeutil.TimeStamp(now.Unix()),
		}
		if err := models_sched.CreateRun(ctx, run); err != nil {
			log.Error("Scheduler: enqueue job %q: %v", job.Name, err)
			continue
		}
		job.NextRunUnix = timeutil.TimeStamp(next.Unix())
		if err := models_sched.UpdateJobSchedule(ctx, job); err != nil {
			log.Error("Scheduler: advance job %q: %v", job.Name, err)
		}
		created++
	}
	return created
}

// TriggerNow queues a manual run for the job without touching its schedule.
func TriggerNow(ctx context.Context, job *models_sched.Job, now time.Time) (*models_sched.Run, error) {
	run := &models_sched.Run{
		JobID:      job.ID,
		Trigger:    models_sched.TriggerManual,
		Status:     models_sched.RunStatusPending,
		Params:     job.Params,
		QueuedUnix: timeutil.TimeStamp(now.Unix()),
	}
	return run, models_sched.CreateRun(ctx, run)
}

// TrimOutput keeps a run result inside the stored budget.
func TrimOutput(s string) string {
	if len(s) <= MaxOutputBytes {
		return s
	}
	return s[:MaxOutputBytes] + "\n... (truncated)"
}

// ParseHandlers accepts a comma or newline separated handler list.
func ParseHandlers(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}
