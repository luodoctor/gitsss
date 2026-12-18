// Copyright 2026 The GitSSS Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package webhook

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/neko233-com/gitsss/models/db"
	repo_model "github.com/neko233-com/gitsss/models/repo"
	user_model "github.com/neko233-com/gitsss/models/user"
	model "github.com/neko233-com/gitsss/models/webhook"
	"github.com/neko233-com/gitsss/modules/git"
	"github.com/neko233-com/gitsss/modules/json"
	api "github.com/neko233-com/gitsss/modules/structs"
	"github.com/neko233-com/gitsss/modules/timeutil"
	wh "github.com/neko233-com/gitsss/modules/webhook"
)

type PushSample struct {
	Repository, Branch, Login, Name, Message string
}

type PushPreview struct {
	Reason, Title, Body, Signature string
}

// PreviewPush never loads a receiver or enqueues a task.
func PreviewPush(t NotificationTemplate, sample PushSample) (PushPreview, error) {
	t.ClearLocalFields()
	if err := t.validateRules(); err != nil {
		return PushPreview{}, err
	}
	const sha = "1234567890abcdef1234567890abcdef12345678"
	c := &api.PayloadCommit{ID: sha, Message: sample.Message}
	p := &api.PushPayload{
		Ref: "refs/heads/" + sample.Branch, After: sha, HeadCommit: c, Commits: []*api.PayloadCommit{c}, TotalCommits: 1,
		Repo: &api.Repository{FullName: sample.Repository, HTMLURL: "https://example.org/demo/project"}, Sender: &api.User{UserName: sample.Login, FullName: sample.Name}, CompareURL: "https://example.org/demo/project/compare/base...head",
	}
	data, err := p.JSONPayload()
	if err != nil {
		return PushPreview{}, err
	}
	w := &model.Webhook{HookEvent: &t.Events}
	s := t.Settings
	switch {
	case !w.HasEvent(wh.HookEventPush) || !notificationEventMatches(s, wh.HookEventPush, data):
		return PushPreview{Reason: "event"}, nil
	case !checkBranchFilter(t.Events.BranchFilter, git.RefName(p.Ref)):
		return PushPreview{Reason: "branch"}, nil
	case s.SkipSync && syncOnly(p):
		return PushPreview{Reason: "sync"}, nil
	}
	if ok, err := NotificationMatches(s, data); err != nil || !ok {
		return PushPreview{Reason: "actor"}, err
	}
	m, err := buildNotificationMessage(s, &model.HookTask{EventType: wh.HookEventPush, PayloadContent: string(data)})
	if err != nil {
		return PushPreview{}, err
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return PushPreview{}, err
	}
	a := notificationAliases(wh.HookEventPush, m.Body, payload)
	return PushPreview{Title: m.Title, Body: m.Body, Signature: a["branch"] + " | " + a["trackId"] + " | " + a["actorLabel"]}, nil
}

// BindingRow deliberately excludes endpoint URLs, headers, secrets and raw metadata.
type BindingRow struct {
	ID                                   int64
	Scope, TemplateID, Branch, Selection string
	Active, Overlap                      bool
}

func NotificationBindings(ctx context.Context, kind string) ([]BindingRow, error) {
	var hooks []*model.Webhook
	if err := db.GetEngine(ctx).Where("type=?", kind).Cols("id", "repo_id", "owner_id", "is_system_webhook", "url", "events", "meta", "is_active").Asc("id").Find(&hooks); err != nil {
		return nil, err
	}
	var repoIDs, ownerIDs []int64
	for _, h := range hooks {
		if h.RepoID > 0 {
			repoIDs = append(repoIDs, h.RepoID)
		} else if h.OwnerID > 0 {
			ownerIDs = append(ownerIDs, h.OwnerID)
		}
	}
	repos, err := repo_model.GetRepositoriesMapByIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	owners, err := user_model.GetUsersByIDs(ctx, ownerIDs)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, u := range owners {
		names[u.ID] = u.Name
	}
	rows := make([]BindingRow, 0, len(hooks))
	destinations := map[string][]int{}
	for i, h := range hooks {
		s, err := GetNotificationSettings(h.Meta)
		if err != nil {
			return nil, err
		}
		row := BindingRow{ID: h.ID, Active: h.IsActive, TemplateID: s.TemplateID, Branch: h.BranchFilter, Selection: fmt.Sprintf("%d:%s", h.ID, s.TemplateID)}
		switch {
		case h.RepoID > 0:
			row.Scope = fmt.Sprintf("repo #%d", h.RepoID)
			if r := repos[h.RepoID]; r != nil {
				row.Scope = r.FullName()
				h.OwnerID = r.OwnerID
			}
		case h.OwnerID > 0:
			row.Scope = names[h.OwnerID] + "/*"
		case h.IsSystemWebhook:
			row.Scope = "*"
		default:
			row.Scope = "default"
		}
		if kind == wh.FEISHU && h.IsActive && h.URL != "" && row.Scope != "default" {
			for _, j := range destinations[h.URL] {
				other := hooks[j]
				if h.IsSystemWebhook || other.IsSystemWebhook || (h.OwnerID == other.OwnerID && (h.RepoID == 0 || other.RepoID == 0 || h.RepoID == other.RepoID)) {
					row.Overlap = true
					rows[j].Overlap = true
				}
			}
			destinations[h.URL] = append(destinations[h.URL], i)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

var errBindingChanged = errors.New("invalid or stale notification binding")

func BindNotifications(ctx context.Context, kind, target string, selected []string) error {
	if !NotificationWebhookSupported(kind) || len(selected) == 0 || len(selected) > 200 {
		return errBindingChanged
	}
	return db.WithTx(ctx, func(ctx context.Context) error {
		if err := ValidateNotificationBinding(ctx, kind, NotificationSettings{TemplateID: target}, ""); err != nil {
			return err
		}
		for _, item := range selected {
			key, previous, ok := strings.Cut(item, ":")
			id, err := strconv.ParseInt(key, 10, 64)
			if !ok || err != nil || id < 1 {
				return errBindingChanged
			}
			w, err := model.GetWebhookByID(ctx, id)
			if err != nil || w.Type != kind {
				return errBindingChanged
			}
			s, err := GetNotificationSettings(w.Meta)
			if err != nil || s.TemplateID != previous {
				return errBindingChanged
			}
			if target == previous {
				continue
			}
			fields := map[string]json.Value{}
			if w.Meta != "" {
				if err := json.Unmarshal([]byte(w.Meta), &fields); err != nil || fields == nil {
					return errBindingChanged
				}
			}
			n := map[string]json.Value{}
			if raw := fields["notification"]; len(raw) > 0 {
				if err := json.Unmarshal(raw, &n); err != nil || n == nil {
					return errBindingChanged
				}
			}
			if target == "" {
				delete(n, "template_id")
			} else {
				n["template_id"], err = json.Marshal(target)
				if err != nil {
					return err
				}
			}
			fields["notification"], err = json.Marshal(n)
			if err != nil {
				return err
			}
			data, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			result, err := db.GetEngine(ctx).Exec("UPDATE webhook SET meta=?,updated_unix=? WHERE id=? AND type=? AND meta=?", string(data), timeutil.TimeStampNow(), id, kind, w.Meta)
			if err != nil {
				return err
			}
			if count, err := result.RowsAffected(); err != nil || count != 1 {
				return errBindingChanged
			}
		}
		return nil
	})
}
