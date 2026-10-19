package api

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Rules the server applies by itself to what new accounts write and to
// what gets reported, each set on the site's settings page and off at 0:
// a post reported by enough different people is hidden and a reply held
// for review; a new account reported by enough people is muted; a new
// account's reply from the address its post's author registered from, or
// one written faster than anyone types, waits for a moderator.

// spamReason is why a new account's writing should wait for a moderator
// under the rules, or empty. post is the post being replied to, nil for a
// post; composeSeconds is how long the writer took, 0 when not known.
func (s *Server) spamReason(ctx context.Context, post *store.Post, composeSeconds float64) (string, error) {
	p := currentPrincipal(ctx)
	if p == nil || p.isStaff() || p.User.TrustLevel > 0 {
		return "", nil
	}
	if fast := s.settingInt(ctx, settingFastPost); fast > 0 && composeSeconds > 0 && composeSeconds < float64(fast) {
		return "填写过快（" + strconv.FormatFloat(composeSeconds, 'f', 0, 64) + " 秒）", nil
	}
	if post != nil && post.Author.ID != p.User.ID && s.settingBool(ctx, settingSockpuppet) {
		same, err := s.store.SameSignupIP(ctx, p.User.ID, post.Author.ID)
		if err != nil {
			return "", storeError(ctx, err, "user")
		}
		if same {
			return "与楼主从同一地址注册", nil
		}
	}
	return "", nil
}

// afterReport applies the rules to what was just reported: enough
// different reporters hide a post or hold a reply, and mute a new
// account. Failures are logged; the report itself stands.
func (s *Server) afterReport(ctx context.Context, report *store.Report) {
	ctx = context.WithoutCancel(ctx)
	if n := s.settingInt(ctx, settingHideAfter); n > 0 {
		reporters, err := s.store.OpenReporters(ctx, report.PostID, report.CommentID)
		if err != nil {
			slog.ErrorContext(ctx, "rules: count reporters", "err", err)
		} else if reporters >= n {
			s.hideReported(ctx, report, reporters)
		}
	}
	if n := s.settingInt(ctx, settingMuteAfter); n > 0 {
		author, err := s.reportedAuthor(ctx, report)
		if err != nil {
			slog.ErrorContext(ctx, "rules: find author", "err", err)
			return
		}
		if author.TrustLevel > 0 || author.Role != store.RoleUser || (author.MutedUntil != nil && author.MutedUntil.After(time.Now())) {
			return
		}
		reporters, err := s.store.OpenReportersOf(ctx, author.ID)
		if err != nil {
			slog.ErrorContext(ctx, "rules: count an author's reporters", "err", err)
		} else if reporters >= n {
			until := time.Now().AddDate(10, 0, 0)
			reason := "被 " + strconv.Itoa(reporters) + " 位用户举报，等待版主处理"
			if _, err := s.store.UpdateUser(ctx, author.ID, store.UserPatch{SetMute: true, MutedUntil: &until, MuteReason: reason}); err != nil {
				slog.ErrorContext(ctx, "rules: mute", "err", err)
				return
			}
			s.logActionBy(ctx, 0, "auto.mute", userTarget(author), map[string]any{"reporters": reporters, "reason": reason})
		}
	}
}

func (s *Server) hideReported(ctx context.Context, report *store.Report, reporters int) {
	details := map[string]any{"reporters": reporters, "post_id": report.PostID}
	if report.CommentID == nil {
		hidden := true
		post, err := s.store.ModeratePost(ctx, report.PostID, store.PostModeration{Hidden: &hidden})
		if err != nil {
			slog.ErrorContext(ctx, "rules: hide post", "err", err)
			return
		}
		s.logActionBy(ctx, 0, "auto.hide", postTarget(post), details)
		return
	}
	held, err := s.store.HoldComment(ctx, *report.CommentID, "被 "+strconv.Itoa(reporters)+" 人举报")
	if err != nil {
		slog.ErrorContext(ctx, "rules: hold comment", "err", err)
		return
	}
	if held {
		s.logActionBy(ctx, 0, "auto.review", target{"comment", *report.CommentID, report.Title}, details)
	}
}

// reportedAuthor is who wrote what the report is about.
func (s *Server) reportedAuthor(ctx context.Context, report *store.Report) (*store.User, error) {
	var authorID int64
	if report.CommentID != nil {
		c, err := s.store.GetComment(ctx, *report.CommentID)
		if err != nil {
			return nil, err
		}
		authorID = c.Author.ID
	} else {
		p, err := s.store.GetPost(ctx, report.PostID)
		if err != nil {
			return nil, err
		}
		authorID = p.Author.ID
	}
	return s.store.GetUser(ctx, authorID)
}
