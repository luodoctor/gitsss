// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

// Scheduler controls the distributed schedule center.
var Scheduler struct {
	Enabled bool
}

func loadSchedulerFrom(rootCfg ConfigProvider) {
	sec := rootCfg.Section("scheduler")
	Scheduler.Enabled = sec.Key("ENABLED").MustBool(true)
}
