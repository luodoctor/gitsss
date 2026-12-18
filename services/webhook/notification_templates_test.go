// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package webhook

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/neko233-com/gitsss/models/unittest"
	model "github.com/neko233-com/gitsss/models/webhook"
	"github.com/neko233-com/gitsss/modules/git"
	api "github.com/neko233-com/gitsss/modules/structs"
	wh "github.com/neko233-com/gitsss/modules/webhook"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotificationTemplateLifecycle(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	tpl := progressTemplate()
	require.Error(t, SaveNotificationTemplate(ctx, &tpl))
	tpl.ID = ""
	tpl.Settings.RepositoryFilter = "private/one"
	tpl.Settings.ExcludeRepository = "private/two"
	tpl.Settings.FeishuRepositoryColors = "private/one = red"
	require.NoError(t, SaveNotificationTemplate(ctx, &tpl))
	first := tpl
	other := progressTemplate()
	other.ID = ""
	other.Name = "Alternative"
	require.NoError(t, SaveNotificationTemplate(ctx, &other))
	require.NotEqual(t, other.ID, tpl.ID)
	local := NotificationSettings{TemplateID: tpl.ID, RepositoryFilter: "org/*", ExcludeRepository: "org/no", MessageTemplate: "local", FeishuRepositoryColors: "org/one = red"}
	meta, err := NotificationMeta(map[string]string{"message_template": "local"}, local)
	require.NoError(t, err)
	hook := &model.Webhook{Type: wh.FEISHU, Meta: meta, URL: "https://example.com/notify", Secret: "fixture", HookEvent: &wh.HookEvent{BranchFilter: "dev"}}
	tpl.Settings.MessageTemplate = "updated"
	require.NoError(t, SaveNotificationTemplate(ctx, &tpl))
	require.Error(t, SaveNotificationTemplate(ctx, &first))
	effective, err := resolveNotificationHook(ctx, hook)
	require.NoError(t, err)
	assert.Equal(t, hook.URL, effective.URL)
	assert.Equal(t, hook.Secret, effective.Secret)
	assert.Equal(t, "main", effective.BranchFilter)
	assert.Equal(t, "dev", hook.BranchFilter)
	assert.Equal(t, meta, hook.Meta)
	s, err := GetNotificationSettings(effective.Meta)
	require.NoError(t, err)
	assert.Equal(t, "updated", s.MessageTemplate)
	assert.Equal(t, local.RepositoryFilter, s.RepositoryFilter)
	assert.Equal(t, local.ExcludeRepository, s.ExcludeRepository)
	assert.Equal(t, local.FeishuRepositoryColors, s.FeishuRepositoryColors)
	assert.Empty(t, tpl.Settings.RepositoryFilter)
	assert.Empty(t, tpl.Settings.ExcludeRepository)
	assert.Empty(t, tpl.Settings.FeishuRepositoryColors)
	require.Error(t, ValidateNotificationBinding(ctx, wh.SLACK, local, ""))
	tpl.Archived = true
	require.NoError(t, SaveNotificationTemplate(ctx, &tpl))
	require.Error(t, ValidateNotificationBinding(ctx, wh.FEISHU, local, ""))
	require.NoError(t, ValidateNotificationBinding(ctx, wh.FEISHU, local, tpl.ID))
	items, err := NotificationTemplates(ctx, wh.FEISHU, "")
	require.NoError(t, err)
	assert.Len(t, items, 2)
	_, err = resolveNotificationHook(ctx, hook)
	require.NoError(t, err)
	local.TemplateID = ""
	hook.Meta, err = NotificationMeta(nil, local)
	require.NoError(t, err)
	restored, err := resolveNotificationHook(ctx, hook)
	require.NoError(t, err)
	require.Same(t, hook, restored)
}

func TestProgressTemplateDelivery(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	bodies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies <- string(b)
		_, _ = io.WriteString(w, `{"code":0}`)
	}))
	t.Cleanup(server.Close)
	const payload = `{"repository":{"full_name":"org/example","html_url":"https://example.org/org/example"},"ref":"refs/heads/main","sender":{"login":"dev","full_name":"开发"},"after":"1234567890abcdef1234567890abcdef12345678","head_commit":{"message":"Merge branch 'main' of https://example.org/org/example"},"commits":[{"message":"Merge branch 'main' of https://example.org/org/example"},{"message":"fix: repair login\nprivate body"}],"total_commits":2}`
	meta, err := NotificationMeta(nil, NotificationSettings{TemplateID: progressID})
	require.NoError(t, err)
	hook := &model.Webhook{RepoID: 3, IsActive: true, Type: wh.FEISHU, URL: server.URL, Meta: meta, Events: `{"branch_filter":"dev"}`}
	require.NoError(t, model.CreateWebhook(ctx, hook))
	task, err := model.CreateHookTask(ctx, &model.HookTask{HookID: hook.ID, EventType: wh.HookEventPush, PayloadContent: payload, PayloadVersion: 2})
	require.NoError(t, err)
	require.NoError(t, Deliver(ctx, task))
	body := <-bodies
	assert.Contains(t, body, "main | 1234567890ab | dev (开发)")
	assert.Contains(t, body, "fix: repair login")
	assert.NotContains(t, body, "Merge branch")
	assert.NotContains(t, body, "private body")
	assert.Contains(t, body, "查看变更")
	s := progressTemplate().Settings
	for _, actor := range []string{"robot_ci", "service[bot]"} {
		ok, err := NotificationMatches(s, []byte(strings.Replace(payload, `"dev"`, `"`+actor+`"`, 1)))
		require.NoError(t, err)
		assert.False(t, ok)
	}
	for _, ref := range []string{"refs/heads/dev", "refs/heads/deploy/test", "refs/tags/main"} {
		assert.False(t, checkBranchFilter(progressTemplate().Events.BranchFilter, git.RefName(ref)))
	}
}

func TestNotificationSyncOnly(t *testing.T) {
	c := &api.PayloadCommit{Message: "Merge branch 'main' of https://example.org/org/repo"}
	p := &api.PushPayload{Ref: "refs/heads/main", TotalCommits: 2, HeadCommit: c, Commits: []*api.PayloadCommit{c, {Message: "Merge remote-tracking branch 'origin/main'\n"}}}
	assert.True(t, syncOnly(p))
	p.TotalCommits++
	assert.False(t, syncOnly(p))
	p.TotalCommits--
	p.Commits[1].Message = "Merge pull request #31"
	assert.False(t, syncOnly(p))
	p.Commits[1].Message = "fix: business change"
	assert.False(t, syncOnly(p))
	p.Commits = p.Commits[:1]
	p.TotalCommits = 1
	p.Ref = "refs/heads/feature"
	assert.False(t, syncOnly(p))
}

func TestNotificationPreview(t *testing.T) {
	sample := PushSample{Repository: "org/example", Branch: "main", Login: "dev", Name: "开发", Message: "fix: search"}
	tpl := progressTemplate()
	m, err := PreviewPush(tpl, sample)
	require.NoError(t, err)
	assert.Equal(t, "main | 1234567890ab | dev (开发)", m.Signature)
	assert.Equal(t, "fix: search", m.Body)
	for _, tc := range []struct{ branch, login, message, reason string }{
		{"dev", "dev", "fix", "branch"}, {"main", "robot_sync", "fix", "actor"}, {"main", "dev", "Merge branch 'main' of https://example.org/org/example", "sync"},
	} {
		sample.Branch, sample.Login, sample.Message = tc.branch, tc.login, tc.message
		m, err = PreviewPush(tpl, sample)
		require.NoError(t, err)
		assert.Equal(t, tc.reason, m.Reason)
	}
	assert.Equal(t, "new", progressSubject(sample.Message, []any{map[string]any{"message": "old"}, map[string]any{"message": "new"}}))
}

func TestNotificationBindBatch(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	var ids []string
	for range 2 {
		h := &model.Webhook{Type: wh.FEISHU, RepoID: 1, IsActive: true, Events: "{}", URL: "https://example.org/feishu-test", Meta: `{"other":41,"notification":{"unknown":true,"repository_filter":"org/*"}}`}
		require.NoError(t, model.CreateWebhook(ctx, h))
		ids = append(ids, strconv.FormatInt(h.ID, 10)+":")
	}
	rows, err := NotificationBindings(ctx, wh.FEISHU)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rows), 2)
	a, b := rows[len(rows)-2], rows[len(rows)-1]
	require.True(t, a.Overlap && b.Overlap)
	require.Error(t, BindNotifications(ctx, wh.FEISHU, progressID, []string{ids[0], ids[1] + "changed"}))
	original, err := model.GetWebhookByID(ctx, a.ID)
	require.NoError(t, err)
	require.NotContains(t, original.Meta, progressID)
	require.NoError(t, BindNotifications(ctx, wh.FEISHU, progressID, ids))
	require.Error(t, BindNotifications(ctx, wh.FEISHU, progressID, ids))
	require.NoError(t, BindNotifications(ctx, wh.FEISHU, "", []string{ids[0] + progressID, ids[1] + progressID}))
	after, err := model.GetWebhookByID(ctx, a.ID)
	require.NoError(t, err)
	require.JSONEq(t, original.Meta, after.Meta)
	require.Equal(t, original.URL, after.URL)
	require.True(t, after.IsActive)
}
