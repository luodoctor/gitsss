// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package webhook

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/neko233-com/gitsss/models/db"
	"github.com/neko233-com/gitsss/models/system"
	webhook_model "github.com/neko233-com/gitsss/models/webhook"
	"github.com/neko233-com/gitsss/modules/glob"
	"github.com/neko233-com/gitsss/modules/json"
	api "github.com/neko233-com/gitsss/modules/structs"
	wh "github.com/neko233-com/gitsss/modules/webhook"

	"github.com/google/uuid"
	"xorm.io/builder"
)

const (
	templatePrefix = "notification-template/"
	progressID     = "feishu-main-progress"
)

// NotificationTemplate never contains a destination, hook secret or authorization header.
type NotificationTemplate struct {
	ID       string `json:"-"`
	Revision int64  `json:"-"`
	Name     string
	Kind     string
	Archived bool
	Events   wh.HookEvent
	Settings NotificationSettings
}

func (t NotificationTemplate) Builtin() bool { return t.ID == progressID }

func progressTemplate() NotificationTemplate {
	return NotificationTemplate{
		ID: progressID, Name: "Main · 项目进展", Kind: wh.FEISHU,
		Events: wh.HookEvent{PushOnly: true, BranchFilter: "main"},
		Settings: NotificationSettings{
			Style: "rich", Language: "zh-CN", SkipBots: true, ExcludeActors: "robot_*", SkipSync: true,
			TitleTemplate:   "项目进展 · {{repository}}",
			MessageTemplate: "{{progressSubject}}",
			PayloadTemplate: `{"msg_type":"interactive","card":{"config":{"wide_screen_mode":true},"header":{"template":"{{color}}","title":{"tag":"plain_text","content":"{{title}}"}},"elements":[{"tag":"div","text":{"tag":"plain_text","content":"{{body}}"}},{"tag":"note","elements":[{"tag":"plain_text","content":"{{branch}} | {{trackId}} | {{actorLabel}}"}]},{"tag":"action","actions":[{"tag":"button","type":"default","text":{"tag":"plain_text","content":"查看变更"},"url":"{{compareUrl}}"}]}]}}`,
		},
	}
}

func templateFromRow(r *system.AppState) (NotificationTemplate, error) {
	var t NotificationTemplate
	err := json.Unmarshal([]byte(r.Content), &t)
	t.ID = strings.TrimPrefix(r.ID, templatePrefix)
	t.Revision = r.Revision
	return t, err
}

func GetNotificationTemplate(ctx context.Context, id string) (NotificationTemplate, error) {
	if id == progressID {
		return progressTemplate(), nil
	}
	if _, err := uuid.Parse(id); err != nil {
		return NotificationTemplate{}, errors.New("invalid notification template ID")
	}
	r, ok, err := db.Get[system.AppState](ctx, builder.Eq{"id": templatePrefix + id})
	if err != nil {
		return NotificationTemplate{}, err
	}
	if !ok {
		return NotificationTemplate{}, errors.New("notification template not found")
	}
	return templateFromRow(r)
}

func NotificationTemplates(ctx context.Context, kind, selected string) ([]NotificationTemplate, error) {
	var rows []*system.AppState
	if err := db.GetEngine(ctx).Where("id LIKE ?", templatePrefix+"%").Asc("id").Find(&rows); err != nil {
		return nil, err
	}
	result := []NotificationTemplate{}
	if kind == "" || kind == wh.FEISHU {
		result = append(result, progressTemplate())
	}
	for _, r := range rows {
		t, err := templateFromRow(r)
		if err != nil {
			return nil, err
		}
		if kind == "" || (t.Kind == kind && (!t.Archived || t.ID == selected)) {
			result = append(result, t)
		}
	}
	return result, nil
}

// Clear local routing even when importing an existing hook.
func (t *NotificationTemplate) ClearLocalFields() {
	t.Settings.TemplateID = ""
	t.Settings.RepositoryFilter = ""
	t.Settings.ExcludeRepository = ""
	t.Settings.FeishuRepositoryColors = ""
}

func SaveNotificationTemplate(ctx context.Context, t *NotificationTemplate) error {
	t.ClearLocalFields()
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" || len([]rune(t.Name)) > 80 || !NotificationWebhookSupported(t.Kind) {
		return errors.New("invalid template name or channel")
	}
	if err := t.validateRules(); err != nil {
		return err
	}
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if t.ID == "" {
		t.ID = uuid.NewString()
		t.Revision = 1
		_, err = db.GetEngine(ctx).Insert(&system.AppState{ID: templatePrefix + t.ID, Revision: 1, Content: string(data)})
		return err
	}
	return t.update(ctx, data)
}

func (t NotificationTemplate) validateRules() error {
	if len(t.Events.BranchFilter) > 512 {
		return errors.New("branch filter exceeds 512 bytes")
	}
	if _, err := glob.Compile(t.Events.BranchFilter); err != nil {
		return err
	}
	if !t.Events.PushOnly && !t.Events.SendEverything && len((&webhook_model.Webhook{HookEvent: &t.Events}).EventsArray()) == 0 {
		return errors.New("select at least one event")
	}
	return t.Settings.ValidateForChannel(t.Kind)
}

func (t *NotificationTemplate) update(ctx context.Context, data []byte) error {
	prior, err := GetNotificationTemplate(ctx, t.ID)
	if err != nil {
		return err
	}
	if prior.Builtin() || prior.Kind != t.Kind {
		return errors.New("template channel cannot change")
	}
	res, err := db.GetEngine(ctx).Exec("UPDATE app_state SET content=?, revision=revision+1 WHERE id=? AND revision=?", string(data), templatePrefix+t.ID, t.Revision)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("template changed, reload before saving")
	}
	t.Revision++
	return nil
}

func ValidateNotificationBinding(ctx context.Context, kind string, s NotificationSettings, previous string) error {
	if s.TemplateID == "" {
		return nil
	}
	t, err := GetNotificationTemplate(ctx, s.TemplateID)
	if err != nil {
		return err
	}
	if t.Kind != kind || t.Archived && previous != t.ID {
		return errors.New("notification template is unavailable for this channel")
	}
	return nil
}

// Resolve on a copy. The persisted local rule remains available when unlinking.
func resolveNotificationHook(ctx context.Context, w *webhook_model.Webhook) (*webhook_model.Webhook, error) {
	local, err := GetNotificationSettings(w.Meta)
	if err != nil || local.TemplateID == "" {
		return w, err
	}
	t, err := GetNotificationTemplate(ctx, local.TemplateID)
	if err != nil {
		return w, err
	}
	if t.Kind != w.Type {
		return w, fmt.Errorf("wrong template channel for webhook %d", w.ID)
	}
	s := t.Settings
	s.RepositoryFilter, s.ExcludeRepository = local.RepositoryFilter, local.ExcludeRepository
	s.FeishuRepositoryColors = local.FeishuRepositoryColors
	var fields map[string]any
	if err := json.Unmarshal([]byte(w.Meta), &fields); err != nil {
		return w, err
	}
	if w.Type == wh.FEISHU {
		fields["message_template"] = s.MessageTemplate
	}
	copyHook := *w
	copyHook.HookEvent = &t.Events
	copyHook.Meta, err = NotificationMeta(fields, s)
	return &copyHook, err
}

func autoMainSync(message string) bool {
	line, _, _ := strings.Cut(message, "\n")
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "Merge branch 'main' of ") || line == "Merge remote-tracking branch 'origin/main'"
}

func syncOnly(push *api.PushPayload) bool {
	if push.Ref != "refs/heads/main" || len(push.Commits) == 0 || push.TotalCommits > len(push.Commits) || push.HeadCommit != nil && !autoMainSync(push.HeadCommit.Message) {
		return false
	}
	for _, commit := range push.Commits {
		if commit == nil || !autoMainSync(commit.Message) {
			return false
		}
	}
	return true
}

func progressSubject(head string, commits []any) string {
	if autoMainSync(head) || head == "" {
		head = ""
		for _, commit := range slices.Backward(commits) {
			msg := notificationString(notificationMap(commit)["message"])
			if msg != "" && !autoMainSync(msg) {
				head = msg
				break
			}
		}
	}
	if head == "" {
		return "查看变更"
	}
	line, _, _ := strings.Cut(head, "\n")
	return notificationLimit(strings.TrimSpace(line), 90)
}
