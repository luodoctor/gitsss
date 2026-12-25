// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package sched

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"context"
	models_sched "github.com/neko233-com/gitsss/models/sched"
	"github.com/neko233-com/gitsss/models/unittest"
	"github.com/neko233-com/gitsss/modules/timeutil"

	_ "github.com/neko233-com/gitsss/models"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m)
}

func TestNextRunAcceptsFiveAndSixFields(t *testing.T) {
	from := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	next, err := NextRun("*/5 * * * *", from)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 26, 10, 5, 0, 0, time.UTC), next.UTC())

	next, err = NextRun("30 * * * * *", from)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 26, 10, 0, 30, 0, time.UTC), next.UTC())

	next, err = NextRun("@every 2h", from)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC), next.UTC())

	_, err = NextRun("not a cron", from)
	assert.Error(t, err)
}

func newTestExecutor(t *testing.T, name string, handlers ...string) (*models_sched.Executor, string) {
	plain, hash := models_sched.NewToken()
	exec := &models_sched.Executor{Name: name, TokenHash: hash, Handlers: models_sched.JoinList(handlers)}
	require.NoError(t, models_sched.CreateExecutor(context.Background(), exec))
	return exec, plain
}

func TestExecutorTokenRoundTrip(t *testing.T) {
	exec, plain := newTestExecutor(t, "exec-token", "report.daily")

	found, err := models_sched.GetExecutorByToken(context.Background(), plain)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, exec.ID, found.ID)
	assert.True(t, found.TokenMatches(plain))
	assert.False(t, found.TokenMatches(plain+"x"))
	assert.True(t, found.CanRun("report.daily"))
	assert.False(t, found.CanRun("backup.run"))
}

func TestManualRunWorksOnPausedJob(t *testing.T) {
	exec, _ := newTestExecutor(t, "exec-paused", "paused.handler")
	job := &models_sched.Job{
		Name: "job-paused", Handler: "paused.handler", Schedule: "@every 1h", Enabled: false,
	}
	require.NoError(t, models_sched.CreateJob(context.Background(), job))

	cronRun := &models_sched.Run{JobID: job.ID, Trigger: models_sched.TriggerCron, Status: models_sched.RunStatusPending}
	require.NoError(t, models_sched.CreateRun(context.Background(), cronRun))
	manualRun, err := TriggerNow(context.Background(), job, time.Now())
	require.NoError(t, err)

	canceled, err := models_sched.CancelPendingCronRuns(context.Background(), time.Now())
	require.NoError(t, err)
	assert.EqualValues(t, 1, canceled, "only the queued cron run is dropped")

	run, _, err := models_sched.ClaimRun(context.Background(), exec, time.Now())
	require.NoError(t, err)
	require.NotNil(t, run, "a manual run must still reach the executor")
	assert.Equal(t, manualRun.ID, run.ID)
}

func TestEnqueueClaimFinish(t *testing.T) {
	exec, _ := newTestExecutor(t, "exec-run", "report.daily")
	now := time.Now()
	job := &models_sched.Job{
		Name: "job-run", Handler: "report.daily", Schedule: "*/5 * * * *",
		Params: `{"day":"yesterday"}`, Enabled: true, NextRunUnix: timeutil.TimeStamp(now.Add(-time.Minute).Unix()),
	}
	require.NoError(t, models_sched.CreateJob(context.Background(), job))

	created := EnqueueDueJobs(context.Background(), now)
	assert.GreaterOrEqual(t, created, 1)

	runs, err := models_sched.ListRuns(context.Background(), job.ID, 10)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.Equal(t, models_sched.RunStatusPending, runs[0].Status)
	assert.Equal(t, `{"day":"yesterday"}`, runs[0].Params)

	reloaded, err := models_sched.GetJobByID(context.Background(), job.ID)
	require.NoError(t, err)
	assert.Greater(t, int64(reloaded.NextRunUnix), now.Unix(), "next run must move forward")

	run, claimedJob, err := models_sched.ClaimRun(context.Background(), exec, now)
	require.NoError(t, err)
	require.NotNil(t, run)
	require.NotNil(t, claimedJob)
	assert.Equal(t, runs[0].ID, run.ID)
	assert.Equal(t, models_sched.RunStatusRunning, run.Status)

	again, _, err := models_sched.ClaimRun(context.Background(), exec, now)
	require.NoError(t, err)
	assert.Nil(t, again, "a claimed run must not be handed out twice")

	finished, err := models_sched.FinishRun(context.Background(), run.ID, exec.ID, models_sched.RunStatusSuccess, 0, "ok", "", now)
	require.NoError(t, err)
	require.NotNil(t, finished)
	assert.Equal(t, models_sched.RunStatusSuccess, finished.Status)
	assert.Equal(t, "ok", finished.Output)
}

func TestClaimSkipsExecutorWithoutHandler(t *testing.T) {
	_, _ = newTestExecutor(t, "exec-other", "other.handler")
	now := time.Now()
	job := &models_sched.Job{
		Name: "job-other", Handler: "report.only", Schedule: "@every 1h",
		Enabled: true, NextRunUnix: timeutil.TimeStamp(now.Add(-time.Hour).Unix()),
	}
	require.NoError(t, models_sched.CreateJob(context.Background(), job))
	EnqueueDueJobs(context.Background(), now)

	exec, _ := models_sched.GetExecutorByName(context.Background(), "exec-other")
	run, _, err := models_sched.ClaimRun(context.Background(), exec, now)
	require.NoError(t, err)
	assert.Nil(t, run)
}

func TestExpireStaleRuns(t *testing.T) {
	exec, _ := newTestExecutor(t, "exec-expire", "slow.handler")
	job := &models_sched.Job{
		Name: "job-expire", Handler: "slow.handler", Schedule: "@every 1h",
		Enabled: true, TimeoutSeconds: 60, NextRunUnix: timeutil.TimeStamp(time.Now().Unix()),
	}
	require.NoError(t, models_sched.CreateJob(context.Background(), job))
	started := time.Now()
	run := &models_sched.Run{
		JobID: job.ID, ExecutorID: exec.ID, Trigger: models_sched.TriggerManual,
		Status: models_sched.RunStatusRunning, StartedUnix: timeutil.TimeStamp(started.Unix()),
	}
	require.NoError(t, models_sched.CreateRun(context.Background(), run))

	expired, err := models_sched.ExpireStaleRuns(context.Background(), started.Add(30*time.Second))
	require.NoError(t, err)
	assert.Zero(t, expired, "run inside its timeout must stay running")

	expired, err = models_sched.ExpireStaleRuns(context.Background(), started.Add(2*time.Minute))
	require.NoError(t, err)
	assert.EqualValues(t, 1, expired)

	stored, err := models_sched.GetRun(context.Background(), run.ID)
	require.NoError(t, err)
	assert.Equal(t, models_sched.RunStatusTimeout, stored.Status)
}
