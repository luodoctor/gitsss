// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package admin

import (
	"net/http"
	"strings"
	"time"

	models_sched "github.com/neko233-com/gitsss/models/sched"
	"github.com/neko233-com/gitsss/modules/log"
	"github.com/neko233-com/gitsss/modules/setting"
	"github.com/neko233-com/gitsss/modules/templates"
	"github.com/neko233-com/gitsss/modules/timeutil"
	"github.com/neko233-com/gitsss/services/context"
	sched_service "github.com/neko233-com/gitsss/services/sched"
)

const (
	tplSchedJobs      templates.TplName = "admin/sched_jobs"
	tplSchedEdit      templates.TplName = "admin/sched_edit"
	tplSchedRuns      templates.TplName = "admin/sched_runs"
	tplSchedExecutors templates.TplName = "admin/sched_executors"
)

// SchedJobView adds display-only timing to a job row.
type SchedJobView struct {
	*models_sched.Job
	NextRun time.Time
	LastRun time.Time
}

// SchedRunView adds the job name to a run row.
type SchedRunView struct {
	*models_sched.Run
	JobName      string
	ExecutorName string
	Duration     string
}

// SchedExecutorView adds liveness to an executor row.
type SchedExecutorView struct {
	*models_sched.Executor
	Online bool
	Seen   string
}

func schedRedirect(ctx *context.Context) {
	ctx.Redirect(setting.AppSubURL + "/-/admin/scheduler")
}

func toJobViews(jobs []*models_sched.Job) []*SchedJobView {
	views := make([]*SchedJobView, 0, len(jobs))
	for _, job := range jobs {
		view := &SchedJobView{Job: job}
		if job.NextRunUnix > 0 {
			view.NextRun = job.NextRunUnix.AsLocalTime()
		}
		if job.LastRunUnix > 0 {
			view.LastRun = job.LastRunUnix.AsLocalTime()
		}
		views = append(views, view)
	}
	return views
}

// SchedJobs renders the schedule center overview.
func SchedJobs(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("admin.scheduler")
	ctx.Data["PageIsAdminScheduler"] = true

	jobs, err := models_sched.ListJobs(ctx)
	if err != nil {
		ctx.ServerError("ListJobs", err)
		return
	}
	execs, err := models_sched.ListExecutors(ctx)
	if err != nil {
		ctx.ServerError("ListExecutors", err)
		return
	}
	now := time.Now()
	online := 0
	handlers := []string{}
	for _, exec := range execs {
		if exec.Online(now, sched_service.HeartbeatWindow) {
			online++
		}
		handlers = append(handlers, exec.HandlersList()...)
	}
	pending, _ := models_sched.CountRuns(ctx, models_sched.RunStatusPending)
	running, _ := models_sched.CountRuns(ctx, models_sched.RunStatusRunning)
	recent, err := models_sched.ListRuns(ctx, 0, 10)
	if err != nil {
		ctx.ServerError("ListRuns", err)
		return
	}

	ctx.Data["Jobs"] = toJobViews(jobs)
	ctx.Data["ExecutorCount"] = len(execs)
	ctx.Data["ExecutorOnline"] = online
	ctx.Data["PendingRuns"] = pending
	ctx.Data["RunningRuns"] = running
	ctx.Data["Handlers"] = sched_service.ParseHandlers(strings.Join(handlers, ","))
	ctx.Data["Runs"] = schedRunViews(ctx, recent, jobs)
	ctx.HTML(http.StatusOK, tplSchedJobs)
}

func schedRunViews(ctx *context.Context, runs []*models_sched.Run, jobs []*models_sched.Job) []*SchedRunView {
	names := map[int64]string{}
	for _, job := range jobs {
		names[job.ID] = job.Name
	}
	execs, _ := models_sched.ListExecutors(ctx)
	execNames := map[int64]string{}
	for _, exec := range execs {
		execNames[exec.ID] = exec.Name
	}
	views := make([]*SchedRunView, 0, len(runs))
	for _, run := range runs {
		view := &SchedRunView{Run: run, JobName: names[run.JobID], ExecutorName: execNames[run.ExecutorID]}
		if view.JobName == "" {
			job, _ := models_sched.GetJobByID(ctx, run.JobID)
			if job != nil {
				view.JobName = job.Name
			}
		}
		if run.StartedUnix > 0 {
			end := time.Now()
			if run.FinishedUnix > 0 {
				end = run.FinishedUnix.AsLocalTime()
			}
			view.Duration = end.Sub(run.StartedUnix.AsLocalTime()).Round(time.Second).String()
		}
		views = append(views, view)
	}
	return views
}

// SchedJobNew renders an empty job form.
func SchedJobNew(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("admin.scheduler")
	ctx.Data["PageIsAdminScheduler"] = true
	ctx.Data["Job"] = &models_sched.Job{Schedule: "*/5 * * * *", TimeoutSeconds: sched_service.DefaultTimeoutSec, Enabled: true}
	ctx.Data["IsNew"] = true
	ctx.HTML(http.StatusOK, tplSchedEdit)
}

// SchedJobEdit renders an existing job.
func SchedJobEdit(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("admin.scheduler")
	ctx.Data["PageIsAdminScheduler"] = true
	job, err := models_sched.GetJobByID(ctx, ctx.PathParamInt64("id"))
	if err != nil {
		ctx.ServerError("GetJobByID", err)
		return
	}
	if job == nil {
		ctx.NotFound(nil)
		return
	}
	ctx.Data["Job"] = job
	ctx.Data["IsNew"] = false
	ctx.HTML(http.StatusOK, tplSchedEdit)
}

// SchedJobPost creates or updates a job.
func SchedJobPost(ctx *context.Context) {
	name := strings.TrimSpace(ctx.FormString("name"))
	handler := strings.TrimSpace(ctx.FormString("handler"))
	schedule := strings.TrimSpace(ctx.FormString("schedule"))
	if name == "" || handler == "" || schedule == "" {
		ctx.Flash.Error(ctx.Tr("admin.scheduler.error.required"))
		schedRedirect(ctx)
		return
	}
	if _, err := sched_service.Parse(schedule); err != nil {
		ctx.Flash.Error(ctx.Tr("admin.scheduler.error.schedule", err.Error()))
		schedRedirect(ctx)
		return
	}
	timeout := ctx.FormInt("timeout_seconds")
	if timeout < 0 {
		timeout = 0
	}
	enabled := ctx.FormString("enabled") != ""
	now := time.Now()

	job := &models_sched.Job{}
	var err error
	if id := ctx.FormInt64("id"); id > 0 {
		job, err = models_sched.GetJobByID(ctx, id)
		if err != nil {
			ctx.ServerError("GetJobByID", err)
			return
		}
		if job == nil {
			ctx.NotFound(nil)
			return
		}
	}
	job.Name = name
	job.Handler = handler
	job.ExecutorName = strings.TrimSpace(ctx.FormString("executor_name"))
	job.Schedule = schedule
	job.Params = strings.TrimSpace(ctx.FormString("params"))
	job.TimeoutSeconds = timeout
	job.Enabled = enabled
	if enabled {
		next, err := sched_service.NextRun(schedule, now)
		if err != nil {
			ctx.Flash.Error(ctx.Tr("admin.scheduler.error.schedule", err.Error()))
			schedRedirect(ctx)
			return
		}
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
		ctx.ServerError("SaveJob", err)
		return
	}
	ctx.Flash.Success(ctx.Tr("admin.scheduler.saved", name))
	schedRedirect(ctx)
}

// SchedJobToggle flips the enabled flag.
func SchedJobToggle(ctx *context.Context) {
	job, err := models_sched.GetJobByID(ctx, ctx.PathParamInt64("id"))
	if err != nil {
		ctx.ServerError("GetJobByID", err)
		return
	}
	if job == nil {
		ctx.NotFound(nil)
		return
	}
	job.Enabled = !job.Enabled
	if job.Enabled {
		next, err := sched_service.NextRun(job.Schedule, time.Now())
		if err != nil {
			ctx.Flash.Error(ctx.Tr("admin.scheduler.error.schedule", err.Error()))
			schedRedirect(ctx)
			return
		}
		job.NextRunUnix = timeutil.TimeStamp(next.Unix())
	} else {
		job.NextRunUnix = 0
	}
	if err := models_sched.UpdateJobSchedule(ctx, job); err != nil {
		ctx.ServerError("UpdateJobSchedule", err)
		return
	}
	schedRedirect(ctx)
}

// SchedJobRun queues one manual run.
func SchedJobRun(ctx *context.Context) {
	job, err := models_sched.GetJobByID(ctx, ctx.PathParamInt64("id"))
	if err != nil {
		ctx.ServerError("GetJobByID", err)
		return
	}
	if job == nil {
		ctx.NotFound(nil)
		return
	}
	if _, err := sched_service.TriggerNow(ctx, job, time.Now()); err != nil {
		ctx.ServerError("TriggerNow", err)
		return
	}
	ctx.Flash.Success(ctx.Tr("admin.scheduler.queued", job.Name))
	schedRedirect(ctx)
}

// SchedJobDelete removes a job and its run history.
func SchedJobDelete(ctx *context.Context) {
	id := ctx.PathParamInt64("id")
	if err := models_sched.DeleteJobRuns(ctx, id); err != nil {
		log.Error("Scheduler: delete runs of job %d: %v", id, err)
	}
	if err := models_sched.DeleteJob(ctx, id); err != nil {
		ctx.ServerError("DeleteJob", err)
		return
	}
	schedRedirect(ctx)
}

// SchedRuns renders the run history.
func SchedRuns(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("admin.scheduler")
	ctx.Data["PageIsAdminScheduler"] = true
	jobID := ctx.FormInt64("job_id")
	runs, err := models_sched.ListRuns(ctx, jobID, 100)
	if err != nil {
		ctx.ServerError("ListRuns", err)
		return
	}
	jobs, err := models_sched.ListJobs(ctx)
	if err != nil {
		ctx.ServerError("ListJobs", err)
		return
	}
	ctx.Data["Runs"] = schedRunViews(ctx, runs, jobs)
	ctx.Data["Jobs"] = jobs
	ctx.Data["FilterJobID"] = jobID
	ctx.HTML(http.StatusOK, tplSchedRuns)
}

// SchedExecutors lists executors and their tokens lifecycle.
func SchedExecutors(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("admin.scheduler")
	ctx.Data["PageIsAdminScheduler"] = true
	execs, err := models_sched.ListExecutors(ctx)
	if err != nil {
		ctx.ServerError("ListExecutors", err)
		return
	}
	now := time.Now()
	views := make([]*SchedExecutorView, 0, len(execs))
	for _, exec := range execs {
		online := exec.Online(now, sched_service.HeartbeatWindow)
		seen := ctx.Locale.TrString("admin.scheduler.never")
		if exec.LastSeenUnix > 0 {
			seen = exec.LastSeenUnix.AsLocalTime().Format("2006-01-02 15:04:05")
		}
		views = append(views, &SchedExecutorView{Executor: exec, Online: online, Seen: seen})
	}
	ctx.Data["Executors"] = views
	ctx.HTML(http.StatusOK, tplSchedExecutors)
}

// SchedExecutorCreate adds an executor and shows its token once.
func SchedExecutorCreate(ctx *context.Context) {
	name := strings.TrimSpace(ctx.FormString("name"))
	handlers := sched_service.ParseHandlers(ctx.FormString("handlers"))
	if name == "" || len(handlers) == 0 {
		ctx.Flash.Error(ctx.Tr("admin.scheduler.error.executor_required"))
		ctx.Redirect(setting.AppSubURL + "/-/admin/scheduler/executors")
		return
	}
	plain, hash := models_sched.NewToken()
	exec := &models_sched.Executor{Name: name, TokenHash: hash, Handlers: models_sched.JoinList(handlers)}
	if err := models_sched.CreateExecutor(ctx, exec); err != nil {
		ctx.Flash.Error(ctx.Tr("admin.scheduler.error.executor_exists", name))
		ctx.Redirect(setting.AppSubURL + "/-/admin/scheduler/executors")
		return
	}
	ctx.Flash.Success(ctx.Tr("admin.scheduler.executor_created", name))
	ctx.Data["NewExecutorName"] = name
	ctx.Data["NewExecutorToken"] = plain
	SchedExecutors(ctx)
}

// SchedExecutorRotate replaces an executor token and shows the new one once.
func SchedExecutorRotate(ctx *context.Context) {
	exec, err := models_sched.GetExecutorByID(ctx, ctx.PathParamInt64("id"))
	if err != nil {
		ctx.ServerError("GetExecutorByID", err)
		return
	}
	if exec == nil {
		ctx.NotFound(nil)
		return
	}
	plain, hash := models_sched.NewToken()
	if err := models_sched.SetExecutorToken(ctx, exec.ID, hash); err != nil {
		ctx.ServerError("SetExecutorToken", err)
		return
	}
	ctx.Flash.Success(ctx.Tr("admin.scheduler.executor_rotated", exec.Name))
	ctx.Data["NewExecutorName"] = exec.Name
	ctx.Data["NewExecutorToken"] = plain
	SchedExecutors(ctx)
}

// SchedExecutorDelete removes an executor.
func SchedExecutorDelete(ctx *context.Context) {
	if err := models_sched.DeleteExecutor(ctx, ctx.PathParamInt64("id")); err != nil {
		ctx.ServerError("DeleteExecutor", err)
		return
	}
	ctx.Redirect(setting.AppSubURL + "/-/admin/scheduler/executors")
}
