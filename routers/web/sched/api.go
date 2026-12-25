// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

// Package sched exposes the executor side of the schedule center. It shares the
// normal web HTTP port and authenticates each executor with its own token.
package sched

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	models_sched "github.com/neko233-com/gitsss/models/sched"
	"github.com/neko233-com/gitsss/modules/log"
	"github.com/neko233-com/gitsss/services/context"
	sched_service "github.com/neko233-com/gitsss/services/sched"
)

const HeartbeatSeconds = 30

// ExecutorToken returns the presented executor token, if any.
func ExecutorToken(ctx *context.Context) string {
	auth := strings.TrimSpace(ctx.Req.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(ctx.Req.Header.Get("X-GitSSS-Scheduler-Token"))
}

// AuthExecutor resolves the caller and writes the error response when it fails.
func AuthExecutor(ctx *context.Context) *models_sched.Executor {
	token := ExecutorToken(ctx)
	if token == "" {
		ctx.JSON(http.StatusUnauthorized, map[string]string{"error": "missing executor token"})
		return nil
	}
	exec, err := models_sched.GetExecutorByToken(ctx, token)
	if err != nil {
		log.Error("Scheduler: lookup executor: %v", err)
		ctx.JSON(http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return nil
	}
	if exec == nil {
		ctx.JSON(http.StatusUnauthorized, map[string]string{"error": "unknown executor token"})
		return nil
	}
	ctx.Resp.Header().Set("Cache-Control", "no-store")
	return exec
}

type heartbeatRequest struct {
	Name     string   `json:"name"`
	Handlers []string `json:"handlers"`
	Version  string   `json:"version"`
	Host     string   `json:"host"`
}

// Heartbeat records that an executor is alive and which handlers it serves.
func Heartbeat(ctx *context.Context) {
	exec := AuthExecutor(ctx)
	if exec == nil {
		return
	}
	req := heartbeatRequest{}
	if ctx.Req.Body != nil {
		_ = json.NewDecoder(ctx.Req.Body).Decode(&req)
	}
	handlers := req.Handlers
	if len(handlers) == 0 {
		handlers = exec.HandlersList()
	}
	now := time.Now()
	if err := models_sched.SaveExecutorHeartbeat(ctx, exec, handlers, req.Version, req.Host, now); err != nil {
		log.Error("Scheduler: heartbeat %q: %v", exec.Name, err)
		ctx.JSON(http.StatusInternalServerError, map[string]string{"error": "cannot record heartbeat"})
		return
	}
	ctx.JSON(http.StatusOK, map[string]any{
		"ok":                true,
		"executor":          exec.Name,
		"heartbeat_seconds": HeartbeatSeconds,
	})
}

// Claim hands the next matching pending run to the executor, or 204 when idle.
func Claim(ctx *context.Context) {
	exec := AuthExecutor(ctx)
	if exec == nil {
		return
	}
	now := time.Now()
	run, job, err := models_sched.ClaimRun(ctx, exec, now)
	if err != nil {
		log.Error("Scheduler: claim for %q: %v", exec.Name, err)
		ctx.JSON(http.StatusInternalServerError, map[string]string{"error": "cannot claim run"})
		return
	}
	if run == nil {
		ctx.Resp.WriteHeader(http.StatusNoContent)
		return
	}
	timeout := job.TimeoutSeconds
	if timeout <= 0 {
		timeout = sched_service.DefaultTimeoutSec
	}
	ctx.JSON(http.StatusOK, map[string]any{
		"run": map[string]any{
			"id":              run.ID,
			"job":             job.Name,
			"handler":         job.Handler,
			"params":          run.Params,
			"timeout_seconds": timeout,
			"trigger":         run.Trigger,
		},
	})
}

type finishRequest struct {
	Status   string `json:"status"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	Error    string `json:"error"`
}

// Finish stores the executor result for a run it owns.
func Finish(ctx *context.Context) {
	exec := AuthExecutor(ctx)
	if exec == nil {
		return
	}
	runID, err := strconv.ParseInt(ctx.PathParam("id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, map[string]string{"error": "invalid run id"})
		return
	}
	req := finishRequest{Status: models_sched.RunStatusSuccess}
	if ctx.Req.Body != nil {
		_ = json.NewDecoder(ctx.Req.Body).Decode(&req)
	}
	now := time.Now()
	run, err := models_sched.FinishRun(ctx, runID, exec.ID, strings.ToLower(req.Status), req.ExitCode,
		sched_service.TrimOutput(req.Output), req.Error, now)
	if err != nil {
		log.Error("Scheduler: finish run %d: %v", runID, err)
		ctx.JSON(http.StatusInternalServerError, map[string]string{"error": "cannot finish run"})
		return
	}
	if run == nil {
		ctx.JSON(http.StatusConflict, map[string]string{"error": "run is not owned by this executor or already finished"})
		return
	}
	if err := models_sched.SetJobLastResult(ctx, run.JobID, run.Status, now); err != nil {
		log.Error("Scheduler: record job %d result: %v", run.JobID, err)
	}
	ctx.JSON(http.StatusOK, map[string]any{"ok": true, "run": run.ID, "status": run.Status})
}
