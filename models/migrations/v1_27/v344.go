// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1_27

import "github.com/neko233-com/gitsss/models/db"

type schedExecutor struct {
	ID           int64  `xorm:"pk autoincr"`
	Name         string `xorm:"UNIQUE VARCHAR(100) NOT NULL"`
	TokenHash    string `xorm:"VARCHAR(64) NOT NULL"`
	Handlers     string `xorm:"TEXT"`
	Labels       string `xorm:"TEXT"`
	Version      string `xorm:"VARCHAR(100)"`
	Host         string `xorm:"VARCHAR(255)"`
	LastSeenUnix int64  `xorm:"INDEX"`
	CreatedUnix  int64  `xorm:"INDEX created"`
	UpdatedUnix  int64  `xorm:"INDEX updated"`
}

func (schedExecutor) TableName() string { return "sched_executor" }

type schedJob struct {
	ID             int64  `xorm:"pk autoincr"`
	Name           string `xorm:"UNIQUE VARCHAR(100) NOT NULL"`
	Handler        string `xorm:"VARCHAR(100) NOT NULL"`
	ExecutorName   string `xorm:"VARCHAR(100)"`
	Schedule       string `xorm:"VARCHAR(100) NOT NULL"`
	Params         string `xorm:"TEXT"`
	TimeoutSeconds int    `xorm:"NOT NULL DEFAULT 0"`
	Enabled        bool   `xorm:"INDEX NOT NULL DEFAULT false"`
	NextRunUnix    int64  `xorm:"INDEX"`
	LastRunUnix    int64  `xorm:"INDEX"`
	LastStatus     string `xorm:"VARCHAR(20)"`
	CreatedUnix    int64  `xorm:"INDEX created"`
	UpdatedUnix    int64  `xorm:"INDEX updated"`
}

func (schedJob) TableName() string { return "sched_job" }

type schedRun struct {
	ID           int64  `xorm:"pk autoincr"`
	JobID        int64  `xorm:"INDEX NOT NULL"`
	ExecutorID   int64  `xorm:"INDEX NOT NULL DEFAULT 0"`
	Trigger      string `xorm:"VARCHAR(20) NOT NULL"`
	Status       string `xorm:"INDEX VARCHAR(20) NOT NULL"`
	Params       string `xorm:"TEXT"`
	QueuedUnix   int64  `xorm:"INDEX"`
	StartedUnix  int64  `xorm:"INDEX"`
	FinishedUnix int64  `xorm:"INDEX"`
	ExitCode     int    `xorm:"NOT NULL DEFAULT 0"`
	Output       string `xorm:"TEXT"`
	Error        string `xorm:"TEXT"`
	CreatedUnix  int64  `xorm:"INDEX created"`
	UpdatedUnix  int64  `xorm:"INDEX updated"`
}

func (schedRun) TableName() string { return "sched_run" }

// AddSchedulerTables creates the distributed schedule center tables.
func AddSchedulerTables(x db.EngineMigration) error {
	return x.Sync(new(schedExecutor), new(schedJob), new(schedRun))
}