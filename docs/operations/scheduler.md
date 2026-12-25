# 分布式定时调度中心

gitsss 内置一个 xxl-job / Airflow 风格的管理中心：调度器在 gitsss 进程里，执行器（业务服务）通过 HTTP 注册并拉取任务。全部走现有 Web 端口，不新增监听端口，也不需要执行器暴露入站端口。

## 组成

| 角色 | 位置 | 说明 |
| --- | --- | --- |
| 调度器 | gitsss 进程 | 每 5 秒扫描到期任务，写入待执行记录，回收超时记录 |
| 执行器 | 业务服务 | 定时心跳 + 拉取任务 + 上报结果，用 HTTPS/HTTP 出站请求即可 |
| 管理界面 | `/-/admin/scheduler` | 任务、执行器、运行记录，手工触发与令牌轮换 |
| 命令行 | `gitsss admin sched` | 与界面同一份数据，便于脚本和 CI |

## 数据

迁移 344 建三张表，独立的 `sched_` 前缀，不碰 Git、LFS、存储路径：

- `sched_executor`：执行器名称、令牌哈希、声明的 handler 列表、最后心跳。
- `sched_job`：任务名、handler、指定执行器（可空）、cron 表达式、参数、超时、启用状态、下次运行时间。
- `sched_run`：一次运行，包含触发方式、状态、开始/结束时间、退出码、输出与错误。

回滚只需换回旧二进制：表是新增的，旧版本不认识也不读写。

## 配置

```ini
[scheduler]
; 默认 true。共享同一数据库的多实例部署时，只在一台上开启。
ENABLED = true
```

## 执行器协议

令牌在管理界面或 `gitsss admin sched executor add` 创建时只显示一次，库中只存 SHA-256。请求头两种写法等价：

```
Authorization: Bearer <token>
X-GitSSS-Scheduler-Token: <token>
```

### 心跳

```http
POST /-/scheduler/api/heartbeat
Content-Type: application/json

{"handlers": ["report.daily"], "version": "1.2.0", "host": "worker-1"}
```

返回 `{"ok":true,"executor":"agent-1","heartbeat_seconds":30}`。建议 30 秒一次；超过 90 秒未心跳视为离线（仅影响展示，不影响已排队任务）。

### 拉取任务

```http
POST /-/scheduler/api/claim
```

有空闲任务时返回：

```json
{
  "run": {
    "id": 12,
    "job": "report.daily",
    "handler": "report.daily",
    "params": "{\"day\":\"yesterday\"}",
    "timeout_seconds": 1800,
    "trigger": "cron"
  }
}
```

没有任务返回 `204 No Content`。领取是原子的：`UPDATE ... WHERE status='pending'` 命中行才算领到，多个执行器并发不会重复执行同一条。

### 上报结果

```http
POST /-/scheduler/api/runs/12/finish
Content-Type: application/json

{"status": "success", "exit_code": 0, "output": "wrote 42 rows"}
```

`status` 取 `success`、`failed`、`canceled`，其余一律按 `failed` 记录。只能由领取该任务的执行器上报，否则返回 `409`。输出超过 64 KiB 会被截断。

## 调度语义

- 支持五段 crontab、带秒的六段、以及 `@every 1h`、`@daily` 这类描述符。
- 任务到期时写入一条 `pending` 记录，然后把 `next_run` 推后；`@every` 按当前时刻计算。
- `executor_name` 留空表示任何声明了该 handler 的执行器都能接；指定后只有该执行器能接。
- 任务超时记为 `timeout`，默认 1800 秒；停了任务后仍可手工触发一次。
- 停用任务后，已排队的 cron 记录会在下一个 tick 标记为 `canceled`，不会永久堆积。
- 表达式写错时任务自动停用，并在日志里写明原因，不会每 5 秒刷屏重试。

## 业务接入

新建执行器并拿到令牌：

```bash
gitsss admin sched executor add --name agent-1 --handlers "report.daily,backup.run"
gitsss admin sched job add --name report.daily --handler report.daily \
  --schedule "*/30 9-18 * * 1-5" --params '{"day":"yesterday"}' --timeout 600
```

一个最小执行器（Go，约 40 行，无第三方依赖）：

```go
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"time"
)

var base, token = "https://gitsss.example.com", "<token>"

func call(path string, in, out any) int {
	body, _ := json.Marshal(in)
	req, _ := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode == 200 {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func main() {
	for {
		call("/-/scheduler/api/heartbeat", map[string]any{"handlers": []string{"report.daily"}}, nil)
		var claimed struct {
			Run struct {
				ID      int64  `json:"id"`
				Handler string `json:"handler"`
				Params  string `json:"params"`
			} `json:"run"`
		}
		if call("/-/scheduler/api/claim", nil, &claimed) == 200 {
			// 按 claimed.Run.Handler 分派，params 是任务里配置的原文
			call("/-/scheduler/api/runs/"+json.Number(claimed.Run.ID).String()+"/finish",
				map[string]any{"status": "success", "output": "ok"}, nil)
		} else {
			time.Sleep(5 * time.Second)
		}
	}
}
```

## 运维

- 接口与页面共用 Web 端口，反向代理只需转发一套规则。
- 管理员页面在「监控 → 调度中心」。运行记录保留最近 100 条展示，接口默认 20 条；删除任务会同时删除它的历史记录。
- 多实例共享数据库时，只在一台开启 `[scheduler] ENABLED`，否则到期任务会被重复入队（领取仍是原子的，不会重复执行，但会产生多余记录）。
- 排错顺序：先看执行器页面是否在线，再看运行记录的 `error`，最后看 gitsss 日志里 `Scheduler:` 前缀的条目。