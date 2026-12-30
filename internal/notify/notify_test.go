package notify_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/chat"
	"keystone/internal/notify"
	"keystone/internal/notify/apnstest"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// Invented values only: a key made for the test, ids of Apple's shape that
// are nobody's, a bundle id under the reserved .invalid name, and device
// tokens of hex digits that no phone has.
const (
	keyID     = "TESTKEY001"
	teamID    = "TESTTEAM01"
	topic     = "invalid.keystone.test"
	tokenOne  = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	tokenTwo  = "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"
	chatTitle = "Plans for the lighthouse picnic"
)

type rig struct {
	t      *testing.T
	in     *tenant.Install
	s      *tenant.Store
	apns   *apnstest.Server
	n      *notify.Notifier
	log    *bytes.Buffer
	now    time.Time
	nowMu  sync.Mutex
	p8     string
	reg    []settings.Setting
	chatID string
}

func newRig(t *testing.T, withKey bool) *rig {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	p, err := in.Create("Notify Test Person")
	if err != nil {
		t.Fatal(err)
	}
	s, err := in.Store(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	p8, pub, err := apnstest.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if withKey {
		k, err := notify.ParseKey(p8, keyID, teamID)
		if err != nil {
			t.Fatal(err)
		}
		if err := notify.StoreKey(in, k); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, in: in, s: s, apns: apnstest.Start(pub), log: &bytes.Buffer{}, p8: p8, reg: reg,
		now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	t.Cleanup(r.apns.Close)
	r.n = notify.New(notify.Options{Install: in, Log: api.NewLog(syncWriter{r}), Config: notify.Config{OpenFor: 90 * time.Second, SendTimeout: 5 * time.Second},
		Now: r.clock, Reach: r.apns.Reach()})
	t.Cleanup(r.n.Close)
	c, err := chat.Create(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec("UPDATE chats SET title = ? WHERE id = ?", chatTitle, c.ID); err != nil {
		t.Fatal(err)
	}
	r.chatID = c.ID
	r.set(notify.KeyAfter, "30s")
	r.set("agents.time_zone", "UTC")
	return r
}

type syncWriter struct{ r *rig }

func (w syncWriter) Write(b []byte) (int, error) {
	w.r.nowMu.Lock()
	defer w.r.nowMu.Unlock()
	return w.r.log.Write(b)
}

func (r *rig) clock() time.Time {
	r.nowMu.Lock()
	defer r.nowMu.Unlock()
	return r.now
}

func (r *rig) advance(d time.Duration) {
	r.nowMu.Lock()
	r.now = r.now.Add(d)
	r.nowMu.Unlock()
}

func (r *rig) set(key, value string) {
	r.t.Helper()
	if err := tenantsettings.Set(context.Background(), r.s, r.reg, tenantsettings.Person, key, value); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) register(token, env string) notify.Device {
	r.t.Helper()
	d, _, err := notify.Register(context.Background(), r.s, notify.Registration{Token: token, Platform: "ios", Environment: env, Topic: topic, Name: "Test phone"},
		"keystone.example.test:9080", r.clock(), 90*time.Second)
	if err != nil {
		r.t.Fatal(err)
	}
	return d
}

func (r *rig) notify(e notify.Event) []apnstest.Notice {
	r.t.Helper()
	before := len(r.apns.Notices())
	r.n.Notify(r.s, e)
	r.n.Wait()
	return r.apns.Notices()[before:]
}

func reply(chatID string) notify.Event {
	return notify.Event{Kind: notify.KindReply, ChatID: chatID, RequestID: "req-test", Took: time.Minute}
}

func TestAReplyThatEndsWhileAwaySendsOneNoticeToEachDevice(t *testing.T) {
	r := newRig(t, true)
	one := r.register(tokenOne, notify.EnvProduction)
	r.register(tokenTwo, notify.EnvDevelopment)
	got := r.notify(reply(r.chatID))
	if len(got) != 2 {
		t.Fatalf("two devices took %d notices, want 2", len(got))
	}
	hosts := map[string]string{}
	for _, n := range got {
		hosts[n.Token] = n.Host
		if n.Proto != "HTTP/2.0" {
			t.Errorf("a notice went over %s, want HTTP/2.0", n.Proto)
		}
		if n.KeyID != keyID || n.TeamID != teamID || n.Topic != topic || n.PushType != "alert" {
			t.Errorf("a notice went with key %q, team %q, topic %q, push type %q", n.KeyID, n.TeamID, n.Topic, n.PushType)
		}
		if n.Collapse != "keystone-"+r.chatID {
			t.Errorf("collapse id %q, want the chat's", n.Collapse)
		}
		aps, _ := n.Payload["aps"].(map[string]any)
		alert, _ := aps["alert"].(map[string]any)
		if alert["title"] != "Your reply is ready" || alert["body"] != chatTitle {
			t.Errorf("the alert says %v", alert)
		}
		if n.Payload["chat_id"] != r.chatID || n.Payload["keystone_kind"] != "reply" {
			t.Errorf("the payload's keys are %v", n.Payload)
		}
	}
	if hosts[tokenOne] != notify.HostProduction || hosts[tokenTwo] != notify.HostDevelopment {
		t.Errorf("the notices named hosts %v: production to %s, development to %s", hosts, notify.HostProduction, notify.HostDevelopment)
	}
	// The audit log has each send, with its kind and outcome and never its
	// words or the token.
	entries, err := audit.List(context.Background(), r.s, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var started, ended int
	for _, e := range entries {
		if e.Action != notify.ActionSend {
			continue
		}
		all := e.Sent + e.Received + e.Actor + e.RequestID
		if strings.Contains(all, chatTitle) || strings.Contains(all, tokenOne) || strings.Contains(all, tokenTwo) || strings.Contains(all, "PRIVATE") {
			t.Errorf("an audit entry holds words, a token or the key: %+v", e)
		}
		switch e.Outcome {
		case audit.OutcomeStarted:
			started++
			if !strings.Contains(e.Sent, `"kind":"reply"`) {
				t.Errorf("a started entry does not say its kind: %s", e.Sent)
			}
		case audit.OutcomeOK:
			ended++
		}
	}
	if started != 2 || ended != 2 {
		t.Errorf("the audit log has %d started and %d ok sends, want 2 and 2", started, ended)
	}
	// Nothing of the notice, the tokens or the key is in the server's log.
	for _, secret := range []string{chatTitle, tokenOne, tokenTwo, "PRIVATE KEY", strings.Split(r.p8, "\n")[1]} {
		if strings.Contains(r.log.String(), secret) {
			t.Errorf("the server's log holds %q", secret)
		}
	}
	d, err := notify.GetDevice(context.Background(), r.s, one.ID, r.clock(), time.Minute)
	if err != nil || d.LastOutcome != "sent" || d.LastSent == nil {
		t.Errorf("the device's last send reads %+v, %v", d, err)
	}
}

func TestTheRulesHoldNoticesBack(t *testing.T) {
	r := newRig(t, true)
	d := r.register(tokenOne, notify.EnvProduction)

	if got := r.notify(notify.Event{Kind: notify.KindReply, ChatID: r.chatID, Took: 10 * time.Second}); len(got) != 0 {
		t.Errorf("a reply within notify.after sent %d notices", len(got))
	}
	if got := r.notify(notify.Event{Kind: notify.KindReply, ChatID: r.chatID, Took: time.Minute, Watched: true}); len(got) != 0 {
		t.Errorf("a reply a screen was reading sent %d notices", len(got))
	}
	// The app is at the front, on this chat: nothing; on another: a notice.
	if err := notify.SetState(context.Background(), r.s, d.ID, notify.State{Open: true, ChatID: r.chatID}, r.clock()); err != nil {
		t.Fatal(err)
	}
	if got := r.notify(reply(r.chatID)); len(got) != 0 {
		t.Errorf("a reply in the chat the app has open sent %d notices", len(got))
	}
	// Its word lapses after notify.open_for.
	r.advance(2 * time.Minute)
	if got := r.notify(reply(r.chatID)); len(got) != 1 {
		t.Errorf("a reply after the app's word lapsed sent %d notices, want 1", len(got))
	}
	// notify.gap: a second event within it sends nothing.
	r.advance(30 * time.Second)
	if got := r.notify(notify.Event{Kind: notify.KindApproval, ChatID: r.chatID}); len(got) != 0 {
		t.Errorf("a card within notify.gap of the last notice sent %d", len(got))
	}
	r.advance(2 * time.Minute)
	if got := r.notify(notify.Event{Kind: notify.KindApproval, ChatID: r.chatID}); len(got) != 1 {
		t.Errorf("a card after notify.gap sent %d, want 1", len(got))
	}
	// notify.kinds and notify.on.
	r.advance(5 * time.Minute)
	r.set(notify.KeyKinds, "approval")
	if got := r.notify(notify.Event{Kind: notify.KindJob, ChatID: r.chatID}); len(got) != 0 {
		t.Errorf("a kind left out of notify.kinds sent %d", len(got))
	}
	r.set(notify.KeyKinds, "approval,reply,job")
	r.set(notify.KeyOn, "false")
	if got := r.notify(notify.Event{Kind: notify.KindJob, ChatID: r.chatID}); len(got) != 0 {
		t.Errorf("notify.on false sent %d", len(got))
	}
	r.set(notify.KeyOn, "true")
	if got := r.notify(notify.Event{Kind: notify.KindJob, ChatID: r.chatID}); len(got) != 1 {
		t.Errorf("a finished task sent %d, want 1", len(got))
	} else if aps, _ := got[0].Payload["aps"].(map[string]any); aps["alert"].(map[string]any)["title"] != "Your task is done" {
		t.Errorf("a finished task's notice says %v", aps["alert"])
	}
}

func TestAHeldChatNeverSendsItsTitle(t *testing.T) {
	r := newRig(t, true)
	r.register(tokenOne, notify.EnvProduction)
	other, err := chat.Create(r.s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.DB().Exec("UPDATE chats SET title = 'Second invented chat' WHERE id = ?", other.ID); err != nil {
		t.Fatal(err)
	}
	// The chat is held for sensitive content, as recall marks one.
	if _, err := r.s.DB().Exec(`INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('turn-held', ?, 'done', 'req-held', 'person', '{}', '2026-12-20T12:00:00.000Z')`, r.chatID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.DB().Exec(`INSERT INTO turn_recall(turn_id, chat_id, sensitive) VALUES('turn-held', ?, 1)`, r.chatID); err != nil {
		t.Fatal(err)
	}
	got := r.notify(reply(r.chatID))
	if len(got) != 1 {
		t.Fatalf("the held chat sent %d notices, want 1", len(got))
	}
	if strings.Contains(got[0].Raw, chatTitle) {
		t.Errorf("the held chat's notice carries its title: %s", got[0].Raw)
	}
	if got[0].Payload["chat_id"] != r.chatID {
		t.Errorf("the held chat's notice does not carry its id: %s", got[0].Raw)
	}
	// notify.titles off: no title either, for a chat that is not held.
	r.set(notify.KeyTitles, "false")
	got = r.notify(reply(other.ID))
	if len(got) != 1 || strings.Contains(got[0].Raw, "Second invented chat") {
		t.Errorf("with notify.titles off the notice is %v", got)
	}
}

func TestADeviceAppleSaysIsGoneIsRemoved(t *testing.T) {
	r := newRig(t, true)
	d := r.register(tokenOne, notify.EnvProduction)
	r.register(tokenTwo, notify.EnvProduction)
	r.apns.Gone(tokenOne)
	got := r.notify(reply(r.chatID))
	if len(got) != 2 {
		t.Fatalf("two devices took %d notices, want 2", len(got))
	}
	if _, err := notify.GetDevice(context.Background(), r.s, d.ID, r.clock(), time.Minute); err != notify.ErrNoDevice {
		t.Errorf("the gone device is still there: %v", err)
	}
	left, _ := notify.Devices(context.Background(), r.s, r.clock(), time.Minute)
	if len(left) != 1 {
		t.Errorf("%d devices are left, want 1", len(left))
	}
	entries, _ := audit.List(context.Background(), r.s, audit.Filter{})
	refused := 0
	for _, e := range entries {
		if e.Action == notify.ActionSend && e.Outcome == audit.OutcomeRefused && strings.Contains(e.Received, `"gone"`) {
			refused++
		}
	}
	if refused != 1 {
		t.Errorf("the audit log has %d gone sends, want 1", refused)
	}
}

func TestQuietHoursHoldRepliesAndLetCardsThrough(t *testing.T) {
	r := newRig(t, true)
	r.register(tokenOne, notify.EnvProduction)
	r.set(notify.KeyQuietHours, "11:00-13:00") // the rig's clock is 12:00 UTC
	if got := r.notify(reply(r.chatID)); len(got) != 0 {
		t.Errorf("a reply in quiet hours sent %d", len(got))
	}
	other, _ := chat.Create(r.s)
	if got := r.notify(notify.Event{Kind: notify.KindApproval, ChatID: other.ID}); len(got) != 1 {
		t.Errorf("a card in quiet hours sent %d, want 1 with notify.cards_in_quiet on", len(got))
	}
	// The quiet hours end: the held reply goes, once.
	r.advance(90 * time.Minute)
	before := len(r.apns.Notices())
	r.n.QuietEnded(r.s.TenantID())
	r.n.Wait()
	if got := r.apns.Notices()[before:]; len(got) != 1 || got[0].Payload["keystone_kind"] != "reply" {
		t.Errorf("the end of quiet hours sent %v, want the one held reply", got)
	}
	before = len(r.apns.Notices())
	r.n.QuietEnded(r.s.TenantID())
	r.n.Wait()
	if n := len(r.apns.Notices()) - before; n != 0 {
		t.Errorf("a held notice went twice")
	}
}

func TestNothingIsSentWithoutAKey(t *testing.T) {
	r := newRig(t, false)
	d := r.register(tokenOne, notify.EnvProduction)
	if got := r.notify(reply(r.chatID)); len(got) != 0 {
		t.Errorf("with no key %d notices went", len(got))
	}
	if _, err := r.n.Test(context.Background(), r.s, d.ID, "req-test"); err != notify.ErrNotReady {
		t.Errorf("a test notice with no key answered %v, want ErrNotReady", err)
	}
}

func TestAnExpiredTokenIsRenewedOnce(t *testing.T) {
	r := newRig(t, true)
	d := r.register(tokenOne, notify.EnvProduction)
	r.apns.ExpireNext(1)
	out, err := r.n.Test(context.Background(), r.s, d.ID, "req-test")
	if err != nil || out.Outcome != "sent" {
		t.Fatalf("the test notice after an expired token: %+v, %v", out, err)
	}
	if n := r.apns.ProviderTokens(); n != 2 {
		t.Errorf("%d provider tokens were used, want 2: the first and its renewal", n)
	}
}

func TestTheKeyIsCheckedAndSigned(t *testing.T) {
	p8, pub, err := apnstest.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct{ p8, id, team string }{
		{"not a key", keyID, teamID},
		{p8, "short", teamID},
		{p8, keyID, "lower-case1"},
	} {
		if _, err := notify.ParseKey(bad.p8, bad.id, bad.team); err == nil {
			t.Errorf("ParseKey took %q, %q", bad.id, bad.team)
		} else if strings.Contains(err.Error(), strings.Split(p8, "\n")[1]) {
			t.Errorf("an error quotes the key: %v", err)
		}
	}
	k, err := notify.ParseKey(p8, keyID, teamID)
	if err != nil {
		t.Fatal(err)
	}
	srv := apnstest.Start(pub)
	defer srv.Close()
	c, err := notify.CheckKey(context.Background(), k, topic, srv.Reach(), 5*time.Second)
	if err != nil || !c.Accepted {
		t.Fatalf("the key check: %+v, %v", c, err)
	}
	got := srv.Notices()
	if len(got) != 1 || got[0].Host != notify.HostDevelopment || got[0].PushType != "background" {
		t.Errorf("the key check sent %+v, want one silent push to the sandbox", got)
	}
	// Another key's token is refused.
	_, otherPub, _ := apnstest.NewKey()
	other := apnstest.Start(otherPub)
	defer other.Close()
	if c, err := notify.CheckKey(context.Background(), k, topic, other.Reach(), 5*time.Second); err != nil || c.Accepted {
		t.Errorf("a key the service does not know was taken: %+v, %v", c, err)
	}
}

func TestOnlyApplesHostsAreNamed(t *testing.T) {
	for env, want := range map[string]string{"production": "api.push.apple.com", "development": "api.sandbox.push.apple.com"} {
		if got, err := notify.HostFor(env); err != nil || got != want {
			t.Errorf("HostFor(%q) = %q, %v", env, got, err)
		}
	}
	for _, env := range []string{"", "staging", "api.example.test", "https://example.test"} {
		if got, err := notify.HostFor(env); err == nil {
			t.Errorf("HostFor(%q) = %q, want an error", env, got)
		}
	}
	bad := notify.Registration{Token: tokenOne, Platform: "ios", Environment: "https://example.test", Topic: topic}
	if bad.Check() == nil {
		t.Error("a registration with an address for its environment was taken")
	}
}

func TestQuietHoursRead(t *testing.T) {
	q, ok := notify.ParseQuiet("21:00-07:00", time.UTC)
	if !ok || q.None() {
		t.Fatal("21:00-07:00 did not read")
	}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 20, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{at(22, 0), true}, {at(6, 59), true}, {at(7, 0), false}, {at(12, 0), false}, {at(21, 0), true}} {
		if q.In(c.t) != c.want {
			t.Errorf("In(%s) = %v", c.t.Format("15:04"), !c.want)
		}
	}
	if end := q.Ends(at(22, 0)); !end.Equal(time.Date(2026, 12, 21, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("quiet hours from 22:00 end %s", end)
	}
	if _, ok := notify.ParseQuiet("late", time.UTC); ok {
		t.Error("a value that is not two times was read")
	}
	if q, ok := notify.ParseQuiet("", time.UTC); !ok || !q.None() {
		t.Error("empty is not no quiet hours")
	}
}

// The morning brief's notice is about no chat and holds none of its words
// (P22-09). Quiet hours do not stop the one the person set a time for, and
// stop one that comes late.
func TestTheBriefsNoticeSaysOnlyThatItIsReady(t *testing.T) {
	r := newRig(t, true)
	r.register(tokenOne, notify.EnvProduction)
	r.set(notify.KeyQuietHours, "11:00-13:00") // it is noon
	if got := r.notify(notify.Event{Kind: notify.KindBrief}); len(got) != 0 {
		t.Errorf("a late brief in quiet hours sent %d", len(got))
	}
	got := r.notify(notify.Event{Kind: notify.KindBrief, Asked: true})
	if len(got) != 1 {
		t.Fatalf("a brief on time sent %d, want 1", len(got))
	}
	aps, _ := got[0].Payload["aps"].(map[string]any)
	alert, _ := aps["alert"].(map[string]any)
	if alert["title"] != "Your morning brief is ready" || alert["body"] != nil || aps["thread-id"] != "keystone-brief" || got[0].Payload["keystone_kind"] != "brief" || got[0].Payload["chat_id"] != nil {
		t.Errorf("the notice is %v", got[0].Payload)
	}
	r.set(notify.KeyKinds, "approval,reply,job")
	if got := r.notify(notify.Event{Kind: notify.KindBrief, Asked: true}); len(got) != 0 {
		t.Errorf("left out of notify.kinds it sent %d", len(got))
	}
}
