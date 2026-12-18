// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/neko233-com/gitsss/models/unittest"
	model "github.com/neko233-com/gitsss/models/webhook"
	"github.com/neko233-com/gitsss/services/webhook"
	"github.com/neko233-com/gitsss/tests"

	"github.com/stretchr/testify/require"
)

func TestNotificationTemplateWeb(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	const library = "/-/admin/hooks/templates"
	const create = "/user2/repo1/settings/hooks/feishu/new"
	admin := loginUser(t, "user1")
	owner := loginUser(t, "user2")
	owner.MakeRequest(t, NewRequest(t, "GET", library), http.StatusForbidden)
	admin.MakeRequest(t, NewRequest(t, "GET", library), http.StatusOK)
	data := map[string]string{"name": "Main changes", "kind": "feishu", "events": "push_only", "branch_filter": "main", "notification_style": "rich", "notification_skip_sync": "on", "notification_body": "{{progressSubject}}", "notification_repositories": "private/only", "secret": "fixture-private"}
	owner.MakeRequest(t, NewRequestWithValues(t, "POST", library, data), http.StatusForbidden)
	resp := admin.MakeRequest(t, NewRequestWithValues(t, "POST", library, data), http.StatusSeeOther)
	_, id, found := strings.Cut(resp.Header().Get("Location"), "templates?id=")
	require.True(t, found)
	item, err := webhook.GetNotificationTemplate(t.Context(), id)
	require.NoError(t, err)
	require.True(t, item.Settings.SkipSync)
	require.Empty(t, item.Settings.RepositoryFilter)
	resp = owner.MakeRequest(t, NewRequest(t, "GET", create), http.StatusOK)
	require.Contains(t, resp.Body.String(), id)
	require.NotContains(t, resp.Body.String(), "fixture-private")
	form := map[string]string{"payload_url": "https://example.org/test-notification", "events": "push_only", "branch_filter": "custom", "notification_template_id": id, "notification_body": "local body", "notification_repositories": "user2/repo1"}
	owner.MakeRequest(t, NewRequestWithValues(t, "POST", create, form), http.StatusSeeOther)
	hook := unittest.AssertExistsAndLoadBean(t, &model.Webhook{RepoID: 1, URL: form["payload_url"]})
	settings, err := webhook.GetNotificationSettings(hook.Meta)
	require.NoError(t, err)
	require.Equal(t, id, settings.TemplateID)
	require.Equal(t, "local body", settings.MessageTemplate)
	require.False(t, hook.IsActive)
	data["template_id"] = id
	data["revision"] = "1"
	data["preview"] = "1"
	data["sample_branch"] = "dev"
	resp = admin.MakeRequest(t, NewRequestWithValues(t, "POST", library, data), http.StatusOK)
	require.Contains(t, resp.Body.String(), `data-sample-result="branch"`)
	item, err = webhook.GetNotificationTemplate(t.Context(), id)
	require.NoError(t, err)
	require.EqualValues(t, 1, item.Revision)
	resp = admin.MakeRequest(t, NewRequest(t, "GET", library+"?channel=feishu"), http.StatusOK)
	require.NotContains(t, resp.Body.String(), form["payload_url"])
	bind := map[string]string{"channel": "feishu", "target": "local", "selection": strconv.FormatInt(hook.ID, 10) + ":" + id}
	owner.MakeRequest(t, NewRequestWithValues(t, "POST", library+"/bind", bind), http.StatusForbidden)
	admin.MakeRequest(t, NewRequestWithValues(t, "POST", library+"/bind", bind), http.StatusSeeOther)
	restored, err := model.GetWebhookByID(t.Context(), hook.ID)
	require.NoError(t, err)
	settings, err = webhook.GetNotificationSettings(restored.Meta)
	require.NoError(t, err)
	require.Empty(t, settings.TemplateID)
	require.Equal(t, "user2/repo1", settings.RepositoryFilter)
	require.Equal(t, "local body", settings.MessageTemplate)
	require.False(t, restored.IsActive)
	form["notification_template_id"] = "missing"
	owner.MakeRequest(t, NewRequestWithValues(t, "POST", create, form), http.StatusUnprocessableEntity)
}
