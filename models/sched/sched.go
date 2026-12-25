// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

// Package sched stores the distributed schedule center: executors that pull
// work, the jobs they run, and every run attempt.
package sched

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"time"

	"github.com/neko233-com/gitsss/models/db"
	"github.com/neko233-com/gitsss/modules/timeutil"
	"github.com/neko233-com/gitsss/modules/util"
)

func init() {
	db.RegisterModel(new(Executor))
	db.RegisterModel(new(Job))
	db.RegisterModel(new(Run))
}

const (
	RunStatusPending  = "pending"
	RunStatusRunning  = "running"
	RunStatusSuccess  = "success"
	RunStatusFailed   = "failed"
	RunStatusTimeout  = "timeout"
	RunStatusCanceled = "canceled"

	TriggerCron   = "cron"
	TriggerManual = "manual"
)

// Executor is a worker process that registers here and pulls runs by HTTP.
type Executor struct {
	ID           int64              `xorm:"pk autoincr"`
	Name         string             `xorm:"UNIQUE VARCHAR(100) NOT NULL"`
	TokenHash    string             `xorm:"VARCHAR(64) NOT NULL"`
	Handlers     string             `xorm:"TEXT"`
	Labels       string             `xorm:"TEXT"`
	Version      string             `xorm:"VARCHAR(100)"`
	Host         string             `xorm:"VARCHAR(255)"`
	LastSeenUnix timeutil.TimeStamp `xorm:"INDEX"`
	CreatedUnix  timeutil.TimeStamp `xorm:"INDEX created"`
	UpdatedUnix  timeutil.TimeStamp `xorm:"INDEX updated"`
}

func (Executor) TableName() string { return "sched_executor" }

// Job is one scheduled unit of work, addressed by handler name at an executor.
type Job struct {
	ID             int64              `xorm:"pk autoincr"`
	Name           string             `xorm:"UNIQUE VARCHAR(100) NOT NULL"`
	Handler        string             `xorm:"VARCHAR(100) NOT NULL"`
	ExecutorName   string             `xorm:"VARCHAR(100)"` // empty means any executor with the handler
	Schedule       string             `xorm:"VARCHAR(100) NOT NULL"`
	Params         string             `xorm:"TEXT"`
	TimeoutSeconds int                `xorm:"NOT NULL DEFAULT 0"`
	Enabled        bool               `xorm:"INDEX NOT NULL DEFAULT false"`
	NextRunUnix    timeutil.TimeStamp `xorm:"INDEX"`
	LastRunUnix    timeutil.TimeStamp `xorm:"INDEX"`
	LastStatus     string             `xorm:"VARCHAR(20)"`
	CreatedUnix    timeutil.TimeStamp `xorm:"INDEX created"`
	UpdatedUnix    timeutil.TimeStamp `xorm:"INDEX updated"`
}

func (Job) TableName() string { return "sched_job" }

// Run is one attempt of a job. Executors claim pending runs and report back.
type Run struct {
	ID           int64              `xorm:"pk autoincr"`
	JobID        int64              `xorm:"INDEX NOT NULL"`
	ExecutorID   int64              `xorm:"INDEX NOT NULL DEFAULT 0"`
	Trigger      string             `xorm:"VARCHAR(20) NOT NULL"`
	Status       string             `xorm:"INDEX VARCHAR(20) NOT NULL"`
	Params       string             `xorm:"TEXT"`
	QueuedUnix   timeutil.TimeStamp `xorm:"INDEX"`
	StartedUnix  timeutil.TimeStamp `xorm:"INDEX"`
	FinishedUnix timeutil.TimeStamp `xorm:"INDEX"`
	ExitCode     int                `xorm:"NOT NULL DEFAULT 0"`
	Output       string             `xorm:"TEXT"`
	Error        string             `xorm:"TEXT"`
	CreatedUnix  timeutil.TimeStamp `xorm:"INDEX created"`
	UpdatedUnix  timeutil.TimeStamp `xorm:"INDEX updated"`
}

func (Run) TableName() string { return "sched_run" }

// NewToken returns a plaintext token for an executor and the hash to store.
func NewToken() (plain, hash string) {
	plain = util.CryptoRandomString(48)
	return plain, HashToken(plain)
}

// HashToken is the only form of a token kept in the database.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(plain)))
	return hex.EncodeToString(sum[:])
}

// TokenMatches compares a presented token against the stored hash in constant time.
func (e *Executor) TokenMatches(plain string) bool {
	return subtle.ConstantTimeCompare([]byte(e.TokenHash), []byte(HashToken(plain))) == 1
}

// HandlersList returns the declared handler names, tolerating an empty column.
func (e *Executor) HandlersList() []string {
	return splitList(e.Handlers)
}

// CanRun reports whether the executor declares the handler.
func (e *Executor) CanRun(handler string) bool {
	for _, h := range e.HandlersList() {
		if h == handler {
			return true
		}
	}
	return false
}

// Online reports whether the executor heartbeat is inside the window.
func (e *Executor) Online(now time.Time, window time.Duration) bool {
	if e.LastSeenUnix.IsZero() {
		return false
	}
	return now.Sub(e.LastSeenUnix.AsTime()) <= window
}

func splitList(raw string) []string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "[]")
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// JoinList renders handler names into the stored column form.
func JoinList(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		quoted = append(quoted, `"`+item+`"`)
	}
	if len(quoted) == 0 {
		return "[]"
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

func GetExecutorByID(ctx context.Context, id int64) (*Executor, error) {
	e := new(Executor)
	has, err := db.GetEngine(ctx).ID(id).Get(e)
	if err != nil || !has {
		return nil, err
	}
	return e, nil
}

func GetExecutorByName(ctx context.Context, name string) (*Executor, error) {
	e := new(Executor)
	has, err := db.GetEngine(ctx).Where("name = ?", name).Get(e)
	if err != nil || !has {
		return nil, err
	}
	return e, nil
}

func GetExecutorByToken(ctx context.Context, plain string) (*Executor, error) {
	if strings.TrimSpace(plain) == "" {
		return nil, nil
	}
	e := new(Executor)
	has, err := db.GetEngine(ctx).Where("token_hash = ?", HashToken(plain)).Get(e)
	if err != nil || !has {
		return nil, err
	}
	return e, nil
}

func ListExecutors(ctx context.Context) ([]*Executor, error) {
	execs := make([]*Executor, 0, 8)
	return execs, db.GetEngine(ctx).OrderBy("name").Find(&execs)
}

func CreateExecutor(ctx context.Context, e *Executor) error {
	_, err := db.GetEngine(ctx).Insert(e)
	return err
}

func UpdateExecutorHeartbeat(ctx context.Context, e *Executor, handlers []string, version, host string, now time.Time) error {
	e.Handlers = JoinList(handlers)
	e.Version = version
	e.Host = host
	e.LastSeenUnix = timeutil.TimeStamp(now.Unix())
	return nil
}

// SaveExecutorHeartbeat persists whatever heartbeat fields were refreshed.
func SaveExecutorHeartbeat(ctx context.Context, e *Executor, handlers []string, version, host string, now time.Time) error {
	_ = UpdateExecutorHeartbeat(ctx, e, handlers, version, host, now)
	_, err := db.GetEngine(ctx).ID(e.ID).Cols("handlers", "version", "host", "last_seen_unix").Update(e)
	return err
}

func DeleteExecutor(ctx context.Context, id int64) error {
	_, err := db.GetEngine(ctx).ID(id).Delete(new(Executor))
	return err
}

// SetExecutorToken stores a rotated token hash.
func SetExecutorToken(ctx context.Context, id int64, hash string) error {
	_, err := db.GetEngine(ctx).Exec("UPDATE sched_executor SET token_hash = ?, updated_unix = ? WHERE id = ?",
		hash, time.Now().Unix(), id)
	return err
}

func ListJobs(ctx context.Context) ([]*Job, error) {
	jobs := make([]*Job, 0, 16)
	return jobs, db.GetEngine(ctx).OrderBy("name").Find(&jobs)
}

func CountJobs(ctx context.Context) (int64, error) {
	return db.GetEngine(ctx).Count(new(Job))
}

func GetJobByID(ctx context.Context, id int64) (*Job, error) {
	j := new(Job)
	has, err := db.GetEngine(ctx).ID(id).Get(j)
	if err != nil || !has {
		return nil, err
	}
	return j, nil
}

func GetJobByName(ctx context.Context, name string) (*Job, error) {
	j := new(Job)
	has, err := db.GetEngine(ctx).Where("name = ?", name).Get(j)
	if err != nil || !has {
		return nil, err
	}
	return j, nil
}

// ListDueJobs returns enabled jobs whose next run time has arrived.
func ListDueJobs(ctx context.Context, now time.Time) ([]*Job, error) {
	jobs := make([]*Job, 0, 16)
	return jobs, db.GetEngine(ctx).
		Where("enabled = ? AND next_run_unix > 0 AND next_run_unix <= ?", true, now.Unix()).
		OrderBy("next_run_unix").
		Find(&jobs)
}

func CreateJob(ctx context.Context, j *Job) error {
	_, err := db.GetEngine(ctx).Insert(j)
	return err
}

// UpdateJobSchedule stores the editable columns of a job.
func UpdateJobSchedule(ctx context.Context, j *Job) error {
	_, err := db.GetEngine(ctx).ID(j.ID).Cols(
		"name", "handler", "executor_name", "schedule", "params", "timeout_seconds", "enabled",
		"next_run_unix", "updated_unix",
	).Update(j)
	return err
}

func DeleteJob(ctx context.Context, id int64) error {
	_, err := db.GetEngine(ctx).ID(id).Delete(new(Job))
	return err
}

// DeleteJobRuns clears the history that belongs to a deleted job.
func DeleteJobRuns(ctx context.Context, jobID int64) error {
	_, err := db.GetEngine(ctx).Where("job_id = ?", jobID).Delete(new(Run))
	return err
}

func CreateRun(ctx context.Context, r *Run) error {
	_, err := db.GetEngine(ctx).Insert(r)
	return err
}

func GetRun(ctx context.Context, id int64) (*Run, error) {
	r := new(Run)
	has, err := db.GetEngine(ctx).ID(id).Get(r)
	if err != nil || !has {
		return nil, err
	}
	return r, nil
}

// ListRuns returns recent runs, optionally filtered by job.
func ListRuns(ctx context.Context, jobID int64, limit int) ([]*Run, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	runs := make([]*Run, 0, limit)
	sess := db.GetEngine(ctx).OrderBy("id DESC").Limit(limit)
	if jobID > 0 {
		sess = sess.Where("job_id = ?", jobID)
	}
	return runs, sess.Find(&runs)
}

func CountRuns(ctx context.Context, status string) (int64, error) {
	return db.GetEngine(ctx).Where("status = ?", status).Count(new(Run))
}

// ClaimRun atomically hands one pending run to the executor. It returns nil when
// nothing matches the executor handlers within maxCandidates.
func ClaimRun(ctx context.Context, exec *Executor, now time.Time) (*Run, *Job, error) {
	pending := make([]*Run, 0, 20)
	if err := db.GetEngine(ctx).Where("status = ?", RunStatusPending).OrderBy("id").Limit(20).Find(&pending); err != nil {
		return nil, nil, err
	}
	jobCache := map[int64]*Job{}
	for _, run := range pending {
		job, ok := jobCache[run.JobID]
		if !ok {
			var err error
			job, err = GetJobByID(ctx, run.JobID)
			if err != nil {
				return nil, nil, err
			}
			jobCache[run.JobID] = job
		}
		if job == nil {
			continue
		}
		// A paused job still runs when someone triggers it by hand.
		if !job.Enabled && run.Trigger != TriggerManual {
			continue
		}
		if job.ExecutorName != "" && job.ExecutorName != exec.Name {
			continue
		}
		if !exec.CanRun(job.Handler) {
			continue
		}
		result, err := db.GetEngine(ctx).Exec(
			"UPDATE sched_run SET status = ?, executor_id = ?, started_unix = ?, updated_unix = ? WHERE id = ? AND status = ?",
			RunStatusRunning, exec.ID, now.Unix(), now.Unix(), run.ID, RunStatusPending,
		)
		if err != nil {
			return nil, nil, err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			continue // another executor won the race
		}
		run.Status = RunStatusRunning
		run.ExecutorID = exec.ID
		run.StartedUnix = timeutil.TimeStamp(now.Unix())
		return run, job, nil
	}
	return nil, nil, nil
}

// FinishRun records the executor result for a run it owns.
func FinishRun(ctx context.Context, runID, executorID int64, status string, exitCode int, output, runErr string, now time.Time) (*Run, error) {
	if status != RunStatusSuccess && status != RunStatusFailed && status != RunStatusCanceled {
		status = RunStatusFailed
	}
	result, err := db.GetEngine(ctx).Exec(
		"UPDATE sched_run SET status = ?, exit_code = ?, output = ?, `error` = ?, finished_unix = ?, updated_unix = ? WHERE id = ? AND executor_id = ? AND status = ?",
		status, exitCode, output, runErr, now.Unix(), now.Unix(), runID, executorID, RunStatusRunning,
	)
	if err != nil {
		return nil, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return nil, nil
	}
	return GetRun(ctx, runID)
}

// ExpireStaleRuns marks runs that overran their job timeout.
func ExpireStaleRuns(ctx context.Context, now time.Time) (int64, error) {
	running := make([]*Run, 0, 32)
	if err := db.GetEngine(ctx).Where("status = ?", RunStatusRunning).Find(&running); err != nil {
		return 0, err
	}
	var expired int64
	for _, run := range running {
		job, err := GetJobByID(ctx, run.JobID)
		if err != nil {
			return expired, err
		}
		timeout := time.Duration(0)
		if job != nil && job.TimeoutSeconds > 0 {
			timeout = time.Duration(job.TimeoutSeconds) * time.Second
		}
		if timeout == 0 {
			timeout = 30 * time.Minute // keep a dead executor from pinning a run forever
		}
		if now.Sub(run.StartedUnix.AsTime()) < timeout {
			continue
		}
		result, err := db.GetEngine(ctx).Exec(
			"UPDATE sched_run SET status = ?, `error` = ?, finished_unix = ?, updated_unix = ? WHERE id = ? AND status = ?",
			RunStatusTimeout, "run exceeded its timeout", now.Unix(), now.Unix(), run.ID, RunStatusRunning,
		)
		if err != nil {
			return expired, err
		}
		affected, _ := result.RowsAffected()
		expired += affected
	}
	return expired, nil
}

// CancelPendingCronRuns drops queued cron runs of paused jobs, which nobody can claim.
func CancelPendingCronRuns(ctx context.Context, now time.Time) (int64, error) {
	result, err := db.GetEngine(ctx).Exec(
		"UPDATE sched_run SET status = ?, `error` = ?, finished_unix = ?, updated_unix = ? WHERE status = ? AND trigger = ? AND job_id IN (SELECT id FROM sched_job WHERE enabled = ?)",
		RunStatusCanceled, "job is paused", now.Unix(), now.Unix(), RunStatusPending, TriggerCron, false,
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// SetJobLastResult records the latest completion on the job row for quick listing.
func SetJobLastResult(ctx context.Context, jobID int64, status string, now time.Time) error {
	_, err := db.GetEngine(ctx).Exec(
		"UPDATE sched_job SET last_status = ?, last_run_unix = ? WHERE id = ?", status, now.Unix(), jobID,
	)
	return err
}
