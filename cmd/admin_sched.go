// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"time"

	models_sched "github.com/neko233-com/gitsss/models/sched"
	"github.com/neko233-com/gitsss/modules/timeutil"
	sched_service "github.com/neko233-com/gitsss/services/sched"

	"github.com/urfave/cli/v3"
)

func newSchedCommand() *cli.Command {
	nameFlag := &cli.StringFlag{Name: "name", Usage: "Executor or job name", Required: true}
	return &cli.Command{
		Name:  "sched",
		Usage: "Manage the distributed schedule center (executors, jobs, runs)",
		Description: `The schedule center lives inside gitsss and shares its HTTP port.
Executors pull runs with POST /-/scheduler/api/claim and authenticate with their own token.
This command manages the same rows the admin page at /-/admin/scheduler edits.`,
		Commands: []*cli.Command{
			{
				Name:  "executor",
				Usage: "Manage executors",
				Commands: []*cli.Command{
					{
						Name: "add", Usage: "Create an executor and print its token once",
						Action: runSchedExecutorAdd,
						Flags:  []cli.Flag{nameFlag, &cli.StringFlag{Name: "handlers", Usage: "Comma separated handler names", Required: true}},
					},
					{Name: "list", Usage: "List executors as JSON", Action: runSchedExecutorList},
					{
						Name: "rotate", Usage: "Replace an executor token and print the new one",
						Action: runSchedExecutorRotate, Flags: []cli.Flag{nameFlag},
					},
					{Name: "delete", Usage: "Delete an executor", Action: runSchedExecutorDelete, Flags: []cli.Flag{nameFlag}},
				},
			},
			{
				Name:  "job",
				Usage: "Manage jobs",
				Commands: []*cli.Command{
					{
						Name: "add", Usage: "Create a job",
						Action: runSchedJobAdd,
						Flags: []cli.Flag{
							nameFlag,
							&cli.StringFlag{Name: "handler", Usage: "Handler the executor implements", Required: true},
							&cli.StringFlag{Name: "schedule", Usage: "Cron expression or @every duration", Required: true},
							&cli.StringFlag{Name: "executor", Usage: "Pin the job to one executor"},
							&cli.StringFlag{Name: "params", Usage: "Params passed to the executor"},
							&cli.IntFlag{Name: "timeout", Value: sched_service.DefaultTimeoutSec, Usage: "Timeout in seconds"},
							&cli.BoolFlag{Name: "disabled", Usage: "Create the job paused"},
							&cli.BoolFlag{Name: "update", Usage: "Update the job when it already exists"},
						},
					},
					{Name: "list", Usage: "List jobs as JSON", Action: runSchedJobList},
					{Name: "run", Usage: "Queue one manual run", Action: runSchedJobRun, Flags: []cli.Flag{nameFlag}},
					{Name: "enable", Usage: "Resume a job", Action: runSchedJobEnable, Flags: []cli.Flag{nameFlag, &cli.BoolFlag{Name: "off"}}},
					{Name: "delete", Usage: "Delete a job and its runs", Action: runSchedJobDelete, Flags: []cli.Flag{nameFlag}},
				},
			},
			{Name: "runs", Usage: "List recent runs as JSON", Action: runSchedRuns, Flags: []cli.Flag{
				&cli.StringFlag{Name: "job", Usage: "Only runs of this job"},
				&cli.IntFlag{Name: "limit", Value: 20},
			}},
		},
	}
}

func runSchedExecutorAdd(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	handlers := sched_service.ParseHandlers(c.String("handlers"))
	if len(handlers) == 0 {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "at least one handler is required"})
	}
	plain, hash := models_sched.NewToken()
	exec := &models_sched.Executor{Name: c.String("name"), TokenHash: hash, Handlers: models_sched.JoinList(handlers)}
	if err := models_sched.CreateExecutor(ctx, exec); err != nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
	}
	return writeIndentedJSON(c.Writer, map[string]any{
		"id": exec.ID, "name": exec.Name, "handlers": handlers, "token": plain,
		"note": "store the token now, only its hash is kept",
	})
}

func runSchedExecutorList(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	execs, err := models_sched.ListExecutors(ctx)
	if err != nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
	}
	now := time.Now()
	out := make([]map[string]any, 0, len(execs))
	for _, exec := range execs {
		out = append(out, map[string]any{
			"id": exec.ID, "name": exec.Name, "handlers": exec.HandlersList(),
			"online": exec.Online(now, sched_service.HeartbeatWindow), "host": exec.Host, "version": exec.Version,
		})
	}
	return writeIndentedJSON(c.Writer, out)
}

func runSchedExecutorRotate(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	exec, err := models_sched.GetExecutorByName(ctx, c.String("name"))
	if err != nil || exec == nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "executor not found"})
	}
	plain, hash := models_sched.NewToken()
	if err := models_sched.SetExecutorToken(ctx, exec.ID, hash); err != nil {
		return err
	}
	return writeIndentedJSON(c.Writer, map[string]any{"name": exec.Name, "token": plain})
}

func runSchedExecutorDelete(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	exec, err := models_sched.GetExecutorByName(ctx, c.String("name"))
	if err != nil || exec == nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "executor not found"})
	}
	if err := models_sched.DeleteExecutor(ctx, exec.ID); err != nil {
		return err
	}
	return writeIndentedJSON(c.Writer, map[string]any{"deleted": exec.Name})
}

func runSchedJobAdd(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	schedule := c.String("schedule")
	next, err := sched_service.NextRun(schedule, time.Now())
	if err != nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
	}
	enabled := !c.Bool("disabled")
	job, err := models_sched.GetJobByName(ctx, c.String("name"))
	if err != nil {
		return err
	}
	if job == nil {
		job = &models_sched.Job{Name: c.String("name")}
	} else if !c.Bool("update") {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "job exists, pass --update to change it"})
	}
	job.Handler = c.String("handler")
	job.ExecutorName = c.String("executor")
	job.Schedule = schedule
	job.Params = c.String("params")
	job.TimeoutSeconds = c.Int("timeout")
	job.Enabled = enabled
	if enabled {
		job.NextRunUnix = timeutil.TimeStamp(next.Unix())
	} else {
		job.NextRunUnix = 0
	}
	if job.ID > 0 {
		err = models_sched.UpdateJobSchedule(ctx, job)
	} else {
		err = models_sched.CreateJob(ctx, job)
	}
	if err != nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
	}
	return writeIndentedJSON(c.Writer, map[string]any{
		"id": job.ID, "name": job.Name, "handler": job.Handler, "schedule": job.Schedule,
		"enabled": job.Enabled, "next_run": timeutil.TimeStamp(job.NextRunUnix).AsLocalTime().Format(time.RFC3339),
	})
}

func runSchedJobList(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	jobs, err := models_sched.ListJobs(ctx)
	if err != nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
	}
	out := make([]map[string]any, 0, len(jobs))
	for _, job := range jobs {
		next := ""
		if job.NextRunUnix > 0 {
			next = job.NextRunUnix.AsLocalTime().Format(time.RFC3339)
		}
		out = append(out, map[string]any{
			"id": job.ID, "name": job.Name, "handler": job.Handler, "executor": job.ExecutorName,
			"schedule": job.Schedule, "enabled": job.Enabled, "next_run": next, "last_status": job.LastStatus,
		})
	}
	return writeIndentedJSON(c.Writer, out)
}

func runSchedJobRun(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	job, err := models_sched.GetJobByName(ctx, c.String("name"))
	if err != nil || job == nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "job not found"})
	}
	run, err := sched_service.TriggerNow(ctx, job, time.Now())
	if err != nil {
		return err
	}
	return writeIndentedJSON(c.Writer, map[string]any{"queued": job.Name, "run": run.ID})
}

func runSchedJobEnable(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	job, err := models_sched.GetJobByName(ctx, c.String("name"))
	if err != nil || job == nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "job not found"})
	}
	job.Enabled = !c.Bool("off")
	if job.Enabled {
		next, err := sched_service.NextRun(job.Schedule, time.Now())
		if err != nil {
			return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
		}
		job.NextRunUnix = timeutil.TimeStamp(next.Unix())
	} else {
		job.NextRunUnix = 0
	}
	if err := models_sched.UpdateJobSchedule(ctx, job); err != nil {
		return err
	}
	return writeIndentedJSON(c.Writer, map[string]any{"name": job.Name, "enabled": job.Enabled})
}

func runSchedJobDelete(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	job, err := models_sched.GetJobByName(ctx, c.String("name"))
	if err != nil || job == nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": "job not found"})
	}
	_ = models_sched.DeleteJobRuns(ctx, job.ID)
	if err := models_sched.DeleteJob(ctx, job.ID); err != nil {
		return err
	}
	return writeIndentedJSON(c.Writer, map[string]any{"deleted": job.Name})
}

func runSchedRuns(ctx context.Context, c *cli.Command) error {
	if err := initDB(ctx); err != nil {
		return err
	}
	var jobID int64
	if name := c.String("job"); name != "" {
		job, err := models_sched.GetJobByName(ctx, name)
		if err != nil || job == nil {
			return writeIndentedJSON(c.Writer, map[string]string{"error": "job not found"})
		}
		jobID = job.ID
	}
	runs, err := models_sched.ListRuns(ctx, jobID, c.Int("limit"))
	if err != nil {
		return writeIndentedJSON(c.Writer, map[string]string{"error": err.Error()})
	}
	out := make([]map[string]any, 0, len(runs))
	for _, run := range runs {
		out = append(out, map[string]any{
			"id": run.ID, "job_id": run.JobID, "executor_id": run.ExecutorID, "trigger": run.Trigger,
			"status": run.Status, "exit_code": run.ExitCode, "error": run.Error, "output": run.Output,
		})
	}
	return writeIndentedJSON(c.Writer, out)
}
