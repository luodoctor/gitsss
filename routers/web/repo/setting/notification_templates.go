// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

import (
	"net/http"

	model "github.com/neko233-com/gitsss/models/webhook"
	"github.com/neko233-com/gitsss/modules/setting"
	"github.com/neko233-com/gitsss/modules/util"
	"github.com/neko233-com/gitsss/modules/web"
	wh "github.com/neko233-com/gitsss/modules/webhook"
	"github.com/neko233-com/gitsss/services/context"
	"github.com/neko233-com/gitsss/services/forms"
	"github.com/neko233-com/gitsss/services/webhook"
)

func renderTemplates(ctx *context.Context, t webhook.NotificationTemplate, status int) {
	if !loadNotificationTemplates(ctx, "", "") {
		return
	}
	var kinds []string
	for _, kind := range setting.Webhook.Types {
		if webhook.NotificationWebhookSupported(kind) {
			kinds = append(kinds, kind)
		}
	}
	ctx.Data["Title"] = ctx.Tr("admin.notification_templates")
	ctx.Data["PageIsAdminSystemHooks"] = true
	ctx.Data["TemplateEditor"] = true
	ctx.Data["TemplateKinds"] = kinds
	kind := ctx.FormString("channel")
	if !util.SliceContainsString(kinds, kind, false) {
		kind = t.Kind
	}
	if util.SliceContainsString(kinds, kind, false) {
		rows, err := webhook.NotificationBindings(ctx, kind)
		if err != nil {
			ctx.ServerError("NotificationBindings", err)
			return
		}
		counts := map[string]int{}
		for _, row := range rows {
			counts[row.TemplateID]++
		}
		ctx.Data["BindingCounts"] = counts
		ctx.Data["Bindings"] = rows
		ctx.Data["BindingKind"] = kind
		ctx.Data["BindingOpen"] = ctx.FormString("channel") != ""
	}
	if ctx.Data["Sample"] == nil {
		ctx.Data["Sample"] = webhook.PushSample{Repository: "demo/project", Branch: "main", Login: "dev", Name: "Alex", Message: "fix: improve search"}
	}
	ctx.Data["TemplateItem"] = t
	ctx.Data["NotificationSettings"] = t.Settings
	ctx.Data["Webhook"] = &model.Webhook{HookEvent: &t.Events}
	ctx.HTML(status, "admin/notification_templates")
}

// NotificationTemplates is mounted only in the site administration group.
func NotificationTemplates(ctx *context.Context) {
	t := webhook.NotificationTemplate{Kind: wh.FEISHU, Events: wh.HookEvent{PushOnly: true, BranchFilter: "main"}}
	t.Settings, _ = webhook.GetNotificationSettings("")
	if id := ctx.FormString("id"); id != "" {
		item, err := webhook.GetNotificationTemplate(ctx, id)
		if err != nil {
			ctx.NotFound(err)
			return
		}
		t = item
		if t.Builtin() || ctx.FormString("copy") == "1" {
			t.ID = ""
			t.Revision = 0
			t.Archived = false
		}
	} else if source := ctx.FormInt64("source"); source > 0 {
		w, err := model.GetWebhookByID(ctx, source)
		if err != nil || !webhook.NotificationWebhookSupported(w.Type) {
			ctx.NotFound(err)
			return
		}
		t.Name, t.Kind, t.Events = w.Name, w.Type, *w.HookEvent
		t.Settings, err = webhook.GetNotificationSettings(w.Meta)
		if err != nil {
			ctx.ServerError("GetNotificationSettings", err)
			return
		}
		if w.Type == wh.FEISHU && t.Settings.MessageTemplate == "" {
			t.Settings.MessageTemplate = webhook.GetFeishuHook(w).MessageTemplate
		}
		t.ClearLocalFields()
	}
	renderTemplates(ctx, t, http.StatusOK)
}

func SaveNotificationTemplate(ctx *context.Context) {
	f := web.GetForm(ctx).(*forms.NotificationTemplateForm)
	t := webhook.NotificationTemplate{ID: ctx.FormString("template_id"), Name: f.Name, Revision: f.Revision, Archived: f.Archived, Kind: f.Kind, Settings: f.NotificationSettings(), Events: *ParseHookEvent(f.WebhookForm)}
	if ctx.HasError() || !util.SliceContainsString(setting.Webhook.Types, t.Kind, false) {
		renderTemplates(ctx, t, http.StatusUnprocessableEntity)
		return
	}
	if ctx.FormString("preview") == "1" {
		sample := webhook.PushSample{Repository: ctx.FormString("sample_repo"), Branch: ctx.FormString("sample_branch"), Login: ctx.FormString("sample_login"), Name: ctx.FormString("sample_name"), Message: ctx.FormString("sample_message")}
		ctx.Data["Sample"] = sample
		result, err := webhook.PreviewPush(t, sample)
		if err != nil {
			showNotificationSettingsError(ctx, err)
			renderTemplates(ctx, t, http.StatusUnprocessableEntity)
			return
		}
		ctx.Data["Preview"] = result
		renderTemplates(ctx, t, http.StatusOK)
		return
	}
	if err := webhook.SaveNotificationTemplate(ctx, &t); err != nil {
		showNotificationSettingsError(ctx, err)
		renderTemplates(ctx, t, http.StatusUnprocessableEntity)
		return
	}
	ctx.Flash.Success(ctx.Tr("admin.notification_template_saved"))
	ctx.Redirect(setting.AppSubURL + "/-/admin/hooks/templates?id=" + t.ID)
}

func BindNotificationTemplates(ctx *context.Context) {
	kind := ctx.FormString("channel")
	if !util.SliceContainsString(setting.Webhook.Types, kind, false) || ctx.FormString("target") == "" {
		ctx.JSON(http.StatusBadRequest, ctx.Tr("admin.binding_failed"))
		return
	}
	target := ctx.FormString("target")
	if target == "local" {
		target = ""
	}
	if err := webhook.BindNotifications(ctx, kind, target, ctx.FormStrings("selection")); err != nil {
		ctx.Flash.Error(ctx.Tr("admin.binding_failed"))
	} else {
		ctx.Flash.Success(ctx.Tr("admin.binding_saved"))
	}
	ctx.Redirect(setting.AppSubURL + "/-/admin/hooks/templates?channel=" + kind + "#bindings")
}
