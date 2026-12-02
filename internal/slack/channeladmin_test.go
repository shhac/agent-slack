package slack

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/shhac/agent-slack/internal/mockslack"
)

// When every target is already a member, the result is a sensible no-op: an
// empty invited list and all ids under already_in_channel — not an error.
func TestInviteUsersAllAlreadyIn(t *testing.T) {
	server := mockslack.New()
	server.HandleBody("conversations.invite", map[string]any{"ok": false, "error": "already_in_channel"})
	c := newStandardClient(t, server)

	res, err := InviteUsersToChannel(context.Background(), c, "C1", []string{"U1", "U2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.InvitedUserIDs) != 0 {
		t.Errorf("invited = %v, want none", res.InvitedUserIDs)
	}
	if len(res.AlreadyInChannelUserIDs) != 2 {
		t.Errorf("already-in = %v, want both", res.AlreadyInChannelUserIDs)
	}
}

// Nothing to invite → no API calls at all (the natural short-circuit).
func TestInviteUsersEmptyMakesNoCalls(t *testing.T) {
	server := mockslack.New()
	c := newStandardClient(t, server)

	res, err := InviteUsersToChannel(context.Background(), c, "C1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.InvitedUserIDs) != 0 || len(res.AlreadyInChannelUserIDs) != 0 {
		t.Errorf("res = %+v, want empty", res)
	}
	if n := len(server.CallsFor("conversations.invite")); n != 0 {
		t.Errorf("expected no API calls for an empty invite, got %d", n)
	}
}

func TestInviteUsersMixed(t *testing.T) {
	server := mockslack.New()
	server.HandleWhen("conversations.invite", func(p url.Values) bool { return p.Get("users") == "U1" },
		mockslack.Response{Body: map[string]any{"ok": true}})
	server.HandleWhen("conversations.invite", func(p url.Values) bool { return p.Get("users") == "U2" },
		mockslack.Response{Body: map[string]any{"ok": false, "error": "already_in_channel"}})
	c := newStandardClient(t, server)

	res, err := InviteUsersToChannel(context.Background(), c, "C1", []string{"U1", "U2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.InvitedUserIDs) != 1 || res.InvitedUserIDs[0] != "U1" {
		t.Errorf("invited = %v, want [U1]", res.InvitedUserIDs)
	}
	if len(res.AlreadyInChannelUserIDs) != 1 || res.AlreadyInChannelUserIDs[0] != "U2" {
		t.Errorf("already-in = %v, want [U2]", res.AlreadyInChannelUserIDs)
	}
}

// A non-already-in error aborts the batch rather than being swallowed.
func TestInviteUsersHardErrorAborts(t *testing.T) {
	server := mockslack.New()
	server.HandleBody("conversations.invite", map[string]any{"ok": false, "error": "channel_not_found"})
	c := newStandardClient(t, server)

	if _, err := InviteUsersToChannel(context.Background(), c, "C1", []string{"U1"}); err == nil {
		t.Fatal("a non-already-in error should propagate")
	}
}

// A rename drops the cached conversations.info record, so the next get shows
// the new name instead of the stale one.
func TestRenameConversationInvalidatesChannelInfo(t *testing.T) {
	server := mockslack.New()
	info := func(name string) map[string]any {
		return map[string]any{"ok": true, "channel": map[string]any{"id": "C0GROUPAA", "name": name, "is_mpim": true}}
	}
	server.HandleBody("conversations.info", info("Old Name"))
	server.HandleBody("conversations.rename", info("Lunch Crew"))
	c := cachingClient(t, server, "https://acme.slack.com", t.TempDir(), CacheNormal, time.Now())
	ctx := context.Background()

	if _, _, err := GetChannelInfo(ctx, c, "C0GROUPAA"); err != nil {
		t.Fatal(err)
	}
	renamed, err := RenameConversation(ctx, c, "C0GROUPAA", "  Lunch Crew ")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "Lunch Crew" || !renamed.IsMpim {
		t.Errorf("renamed = %+v", renamed)
	}
	if got := server.CallsFor("conversations.rename")[0].Params.Get("name"); got != "Lunch Crew" {
		t.Errorf("name param = %q, want trimmed", got)
	}
	if _, _, err := GetChannelInfo(ctx, c, "C0GROUPAA"); err != nil {
		t.Fatal(err)
	}
	if n := len(server.CallsFor("conversations.info")); n != 2 {
		t.Errorf("conversations.info calls = %d, want 2 (cache dropped after rename)", n)
	}
}

func TestRenameConversationRejectsEmptyName(t *testing.T) {
	server := mockslack.New()
	c := newStandardClient(t, server)
	if _, err := RenameConversation(context.Background(), c, "C0GROUPAA", "   "); err == nil {
		t.Fatal("expected error for an empty name")
	}
	if n := len(server.CallsFor("conversations.rename")); n != 0 {
		t.Errorf("conversations.rename calls = %d, want 0", n)
	}
}

// The old name leaves the name index: Slack frees it for another channel, so a
// stale entry would resolve #old-name to the renamed one.
func TestRenameConversationRepointsNameIndex(t *testing.T) {
	server := mockslack.New()
	info := func(name string) map[string]any {
		return map[string]any{"ok": true, "channel": map[string]any{"id": "C0PROJAAA", "name": name}}
	}
	server.HandleBody("conversations.info", info("old-name"))
	server.HandleBody("conversations.rename", info("new-name"))
	c := cachingClient(t, server, "https://acme.slack.com", t.TempDir(), CacheNormal, time.Now())
	ctx := context.Background()

	if _, _, err := GetChannelInfo(ctx, c, "C0PROJAAA"); err != nil {
		t.Fatal(err)
	}
	if _, err := RenameConversation(ctx, c, "C0PROJAAA", "new-name"); err != nil {
		t.Fatal(err)
	}
	if id, ok := c.cachedChannelID("new-name"); !ok || id != "C0PROJAAA" {
		t.Errorf("new-name → %q, %v; want C0PROJAAA", id, ok)
	}
	if id, ok := c.cachedChannelID("old-name"); ok {
		t.Errorf("old-name still resolves to %q", id)
	}
	if ch, ok := c.cachedChannel("C0PROJAAA"); !ok || ch.Name != "new-name" {
		t.Errorf("entity store = %+v, %v", ch, ok)
	}
}

// A rename Slack refuses, or answers without a channel, leaves the caches as
// they were.
func TestRenameConversationFailureKeepsCaches(t *testing.T) {
	for name, body := range map[string]map[string]any{
		"slack error": {"ok": false, "error": "name_taken"},
		"no channel":  {"ok": true},
	} {
		t.Run(name, func(t *testing.T) {
			server := mockslack.New()
			server.HandleBody("conversations.info", map[string]any{
				"ok": true, "channel": map[string]any{"id": "C0PROJAAA", "name": "old-name"},
			})
			server.HandleBody("conversations.rename", body)
			c := cachingClient(t, server, "https://acme.slack.com", t.TempDir(), CacheNormal, time.Now())
			ctx := context.Background()

			if _, _, err := GetChannelInfo(ctx, c, "C0PROJAAA"); err != nil {
				t.Fatal(err)
			}
			if _, err := RenameConversation(ctx, c, "C0PROJAAA", "new-name"); err == nil {
				t.Fatal("expected error")
			}
			if _, _, err := GetChannelInfo(ctx, c, "C0PROJAAA"); err != nil {
				t.Fatal(err)
			}
			if n := len(server.CallsFor("conversations.info")); n != 1 {
				t.Errorf("conversations.info calls = %d, want 1 (cache kept)", n)
			}
			if id, ok := c.cachedChannelID("old-name"); !ok || id != "C0PROJAAA" {
				t.Errorf("old-name → %q, %v; want it kept", id, ok)
			}
		})
	}
}
