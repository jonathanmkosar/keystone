// Package notify sends a short notice to a person's iPhone through Apple's
// push service (APNs) when something wants them while the Keystone app is
// not open on it (P22-04, decision 1077): a card that waits for an answer,
// a reply that finished, a scheduled task, background task or research
// that finished.
//
// A notice says its kind in words and, by notify.titles, the chat's title;
// a chat held for sensitive content, and an incognito chat, never send
// their title. It carries the chat's id so a tap opens it, and nothing
// else of the chat. It goes to Apple's two hosts and nowhere else, signed
// with the install's .p8 key from the install vault, and each send is in
// the person's audit log with its kind and outcome, never its words.
//
// The turn runner, the task runner and research call Notify through a
// Func they are given; a nil Func sends nothing. docs/architecture/notify.md
// describes the rules and the contract the iPhone app keeps.
package notify

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/knowledge/memory"
	"keystone/internal/knowledge/recall"
	"keystone/internal/problems"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// Kind is what a notice is about.
type Kind string

const (
	// KindApproval is a card that waits for the person's answer.
	KindApproval Kind = "approval"
	// KindReply is a reply that finished after notify.after.
	KindReply Kind = "reply"
	// KindJob is a scheduled task, a background task or research that
	// finished, with its result in the chat.
	KindJob Kind = "job"
	// KindBrief is the morning brief, ready to be read (P22-09). It is about
	// no chat.
	KindBrief Kind = "brief"
	// KindToday is something that came in and is for today (P22-14). It is
	// about no chat either, and does not say what.
	KindToday Kind = "today"
	// KindTest is the one notice POST /api/v1/me/devices/{id}/test sends.
	KindTest Kind = "test"
)

// Words is what a notice of each kind says, as its title on the lock
// screen.
var Words = map[Kind]string{
	KindApproval: "Keystone needs your answer",
	KindReply:    "Your reply is ready",
	KindJob:      "Your task is done",
	KindBrief:    "Your morning brief is ready",
	KindToday:    "Something needs you today",
	KindTest:     "Notices from Keystone are on",
}

// The person's settings, in settings/notify.json.
const (
	KeyOn           = "notify.on"
	KeyKinds        = "notify.kinds"
	KeyAfter        = "notify.after"
	KeyGap          = "notify.gap"
	KeyQuietHours   = "notify.quiet_hours"
	KeyCardsInQuiet = "notify.cards_in_quiet"
	KeyTitles       = "notify.titles"
	// keyTimeZone is the person's time zone, agents.time_zone, which quiet
	// hours are read in.
	keyTimeZone = "agents.time_zone"
)

// Actor is the audit log's actor of a send.
const Actor = "notify"

// ActionSend is the audit log's action of a send.
const ActionSend = "apns_send"

// Event is one thing that may send a notice.
type Event struct {
	Kind   Kind
	ChatID string
	// RequestID ties the send to the call or the run that set it off.
	RequestID string
	// Watched says a screen is reading the chat's turn as it streams: a
	// page or the app has the chat open.
	Watched bool
	// Took is how long a reply took, from the person's message to its end.
	Took time.Duration
	// Asked says the person set the time this happens at, so quiet hours do
	// not stop it: a brief on time.
	Asked bool
}

// Func is what the turn runner, the task runner and research are given to
// call. It returns at once: what is sent is sent in the background.
type Func func(s *tenant.Store, e Event)

// Config is the install's settings for notices, in settings/notify.json.
type Config struct {
	OpenFor     time.Duration // notify.open_for
	SendTimeout time.Duration // notify.send_timeout
}

// ReadConfig builds the configuration from wherever setting values are
// kept. get returns the value for a setting's key.
func ReadConfig(get func(key string) (string, bool)) (Config, error) {
	var c Config
	for key, into := range map[string]*time.Duration{"notify.open_for": &c.OpenFor, "notify.send_timeout": &c.SendTimeout} {
		v, ok := get(key)
		if !ok {
			return Config{}, fmt.Errorf("the %s setting is missing", key)
		}
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", key, err)
		}
		if d <= 0 {
			return Config{}, fmt.Errorf("%s must be longer than nothing", key)
		}
		*into = d
	}
	return c, nil
}

// Options is what a Notifier is made with.
type Options struct {
	// Install is the data folder: each person's devices, and the install
	// vault that holds the key.
	Install *tenant.Install
	// Log is the server's own log. Nil means none. Nothing a notice says,
	// no token and no key is ever written to it.
	Log    *api.Log
	Config Config
	// Now is the clock. Nil means the machine's.
	Now func() time.Time
	// Reach is how Apple's host is reached: nil for the network, and a
	// stand-in's for a check (apnstest).
	Reach *Reach
}

// Notifier decides whether an event sends a notice, and sends it.
type Notifier struct {
	o      Options
	client *http.Client
	sign   signer

	regOnce sync.Once
	reg     []settings.Setting
	regErr  error

	mu      sync.Mutex
	closed  bool
	timers  map[string]*time.Timer // tenant: the end of their quiet hours, when notices are held
	saidKey bool                   // "no key" was said once in the log
	wg      sync.WaitGroup
}

// New returns a notifier. It sends nothing until an event comes.
func New(o Options) *Notifier {
	if o.Config.SendTimeout <= 0 {
		o.Config.SendTimeout = 10 * time.Second
	}
	if o.Config.OpenFor <= 0 {
		o.Config.OpenFor = 90 * time.Second
	}
	return &Notifier{o: o, client: newClient(o.Reach, o.Config.SendTimeout), timers: map[string]*time.Timer{}}
}

// Func returns the notifier's Notify as a Func, or nil for a nil notifier.
func (n *Notifier) Func() Func {
	if n == nil {
		return nil
	}
	return n.Notify
}

// Close stops the held notices' timers and waits for the sends under way.
func (n *Notifier) Close() {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.closed = true
	for id, t := range n.timers {
		t.Stop()
		delete(n.timers, id)
	}
	n.mu.Unlock()
	n.wg.Wait()
	n.client.CloseIdleConnections()
}

// Wait waits for the sends under way, for a check.
func (n *Notifier) Wait() { n.wg.Wait() }

func (n *Notifier) now() time.Time {
	if n.o.Now != nil {
		return n.o.Now()
	}
	return time.Now()
}

func (n *Notifier) logf(format string, args ...any) { n.o.Log.Printf(format, args...) }

func (n *Notifier) isClosed() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.closed
}

func (n *Notifier) registry() ([]settings.Setting, error) {
	n.regOnce.Do(func() { n.reg, n.regErr = settings.Registry() })
	return n.reg, n.regErr
}

// person is a person's settings for notices, as they stand.
type person struct {
	on, cardsInQuiet, titles bool
	kinds                    []Kind
	after, gap               time.Duration
	quiet                    Quiet
}

func (n *Notifier) personOf(ctx context.Context, s *tenant.Store) (person, error) {
	reg, err := n.registry()
	if err != nil {
		return person{}, err
	}
	get := func(key string) string {
		v, gerr := tenantsettings.Get(ctx, s, reg, key)
		if gerr != nil && err == nil {
			err = gerr
		}
		return v
	}
	var p person
	p.on, _ = strconv.ParseBool(get(KeyOn))
	p.cardsInQuiet, _ = strconv.ParseBool(get(KeyCardsInQuiet))
	p.titles, _ = strconv.ParseBool(get(KeyTitles))
	for _, k := range strings.Split(get(KeyKinds), ",") {
		switch k := Kind(strings.TrimSpace(k)); k {
		case KindApproval, KindReply, KindJob, KindBrief, KindToday:
			p.kinds = append(p.kinds, k)
		}
	}
	p.after, _ = time.ParseDuration(get(KeyAfter))
	p.gap, _ = time.ParseDuration(get(KeyGap))
	zone := time.Local
	if name := strings.TrimSpace(get(keyTimeZone)); name != "" {
		if z, zerr := time.LoadLocation(name); zerr == nil {
			zone = z
		}
	}
	var ok bool
	if p.quiet, ok = ParseQuiet(get(KeyQuietHours), zone); !ok {
		n.logf("notices: tenant %s: %s does not read as two times of day, such as 21:00-07:00, and is taken as empty", s.TenantID(), KeyQuietHours)
	}
	return p, err
}

// Notify decides whether an event sends a notice, by the person's
// settings and what their screens have open, and sends it in the
// background. It never blocks for Apple's answer.
func (n *Notifier) Notify(s *tenant.Store, e Event) {
	if n == nil || s == nil || e.ChatID == "" && e.Kind != KindBrief && e.Kind != KindToday {
		return
	}
	ctx := context.Background()
	if why := n.decide(ctx, s, e, false); why != "" && why != skipNoDevice && why != skipOff {
		n.logf("notices: %s tenant %s: a %s notice was not sent: %s", e.RequestID, s.TenantID(), e.Kind, why)
	}
}

// Why an event sent nothing. Each is plain words for the server's log.
const (
	skipClosed   = "the server is stopping"
	skipOff      = "notices are off"
	skipKind     = "this kind is not in notify.kinds"
	skipQuick    = "the reply came within notify.after"
	skipWatched  = "a screen has the chat open"
	skipNoDevice = "no phone was added"
	skipGap      = "the chat sent one within notify.gap"
	skipHeld     = "held for the end of quiet hours"
	skipNoKey    = "the install has no APNs key"
	skipNoChat   = "the chat is gone"
	skipQuiet    = "it came late and in quiet hours"
)

// decide is Notify's rule. fromHeld says the event was held through quiet
// hours, which have ended. It returns why nothing was sent, or "".
func (n *Notifier) decide(ctx context.Context, s *tenant.Store, e Event, fromHeld bool) string {
	if n.isClosed() {
		return skipClosed
	}
	p, err := n.personOf(ctx, s)
	if err != nil {
		return "the settings could not be read: " + err.Error()
	}
	if !p.on {
		return skipOff
	}
	if !slices.Contains(p.kinds, e.Kind) {
		return skipKind
	}
	if e.Kind == KindReply && !fromHeld && e.Took < p.after {
		return skipQuick
	}
	if e.Watched {
		return skipWatched
	}
	now := n.now()
	devices, err := Devices(ctx, s, now, n.o.Config.OpenFor)
	if err != nil {
		return "the devices could not be read: " + err.Error()
	}
	if len(devices) == 0 {
		return skipNoDevice
	}
	if e.ChatID == "" { // the brief and what is for today: no chat to look at, and no title
		if p.quiet.In(now) && !e.Asked {
			return skipQuiet
		}
		return n.sendKeyed(s, Notice{Kind: e.Kind}, devices, e.RequestID)
	}
	for _, d := range devices {
		if d.Open && d.OpenChat == e.ChatID {
			return skipWatched
		}
	}
	title, held, err := chatOf(ctx, s, e.ChatID)
	if errors.Is(err, sql.ErrNoRows) {
		return skipNoChat
	}
	if err != nil {
		return "the chat could not be read: " + err.Error()
	}
	if !fromHeld {
		if p.quiet.In(now) && !(e.Kind == KindApproval && p.cardsInQuiet) {
			if err := hold(ctx, s, e, now); err != nil {
				return "it could not be held: " + err.Error()
			}
			n.armQuietEnd(s.TenantID(), p.quiet.Ends(now))
			return skipHeld
		}
		n.flushHeld(ctx, s, p, now) // quiet hours that ended while no timer ran
	}
	if sent, ok, err := lastSent(ctx, s, e.ChatID); err != nil {
		return "the last notice could not be read: " + err.Error()
	} else if ok && p.gap > 0 && now.Sub(sent) < p.gap && !now.Before(sent) {
		return skipGap
	}
	notice := Notice{Kind: e.Kind, ChatID: e.ChatID}
	if p.titles && !held {
		notice.ChatTitle = title
	}
	return n.sendKeyed(s, notice, devices, e.RequestID)
}

// sendKeyed sends a notice with the install's key, when it has one, and
// notes the chat it was about. It returns why nothing was sent, or "".
func (n *Notifier) sendKeyed(s *tenant.Store, notice Notice, devices []Device, requestID string) string {
	key, err := LoadKey(n.o.Install)
	if err != nil {
		n.mu.Lock()
		said := n.saidKey
		n.saidKey = true
		n.mu.Unlock()
		if errors.Is(err, ErrNoKey) && said {
			return ""
		}
		return skipNoKey
	}
	if notice.ChatID != "" {
		if err := noteChat(context.Background(), s, notice.ChatID, n.now()); err != nil {
			return "the notice could not be noted: " + err.Error()
		}
	}
	n.sendAll(s.TenantID(), key, notice, devices, requestID)
	return ""
}

// chatOf returns a chat's title, and whether its title may not leave
// Keystone: a chat held for sensitive content (fixed rule 3's spirit:
// Apple's service carries the notice), or an incognito chat.
func chatOf(ctx context.Context, s *tenant.Store, chatID string) (title string, held bool, err error) {
	if err := s.DB().QueryRowContext(ctx, "SELECT title FROM chats WHERE id = ?", chatID).Scan(&title); err != nil {
		return "", true, err
	}
	sensitive, err := recall.Held(ctx, s, chatID)
	if err != nil {
		return "", true, err
	}
	incognito, err := memory.Incognito(ctx, s, chatID)
	if err != nil {
		return "", true, err
	}
	return title, sensitive || incognito, nil
}

func lastSent(ctx context.Context, s *tenant.Store, chatID string) (time.Time, bool, error) {
	var at string
	err := s.DB().QueryRowContext(ctx, "SELECT sent_at FROM notify_chats WHERE chat_id = ?", chatID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return parseStamp(at), err == nil, err
}

func noteChat(ctx context.Context, s *tenant.Store, chatID string, now time.Time) error {
	_, err := s.DB().ExecContext(ctx, `INSERT INTO notify_chats(chat_id, sent_at) VALUES(?, ?)
		ON CONFLICT(chat_id) DO UPDATE SET sent_at = excluded.sent_at`, chatID, stamp(now))
	return err
}

// hold keeps an event for the end of quiet hours: one for each chat.
func hold(ctx context.Context, s *tenant.Store, e Event, now time.Time) error {
	_, err := s.DB().ExecContext(ctx, `INSERT INTO notify_held(chat_id, kind, held_at) VALUES(?, ?, ?)
		ON CONFLICT(chat_id) DO UPDATE SET kind = excluded.kind, held_at = excluded.held_at`, e.ChatID, string(e.Kind), stamp(now))
	return err
}

// armQuietEnd sets a timer for the end of a person's quiet hours, when the
// notices held through them are sent. A restart loses the timer, not the
// held notices: the person's next event after the quiet hours sends them.
func (n *Notifier) armQuietEnd(tenantID string, at time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || n.timers[tenantID] != nil {
		return
	}
	wait := at.Sub(n.now())
	if wait < 0 {
		wait = 0
	}
	n.timers[tenantID] = time.AfterFunc(wait, func() {
		n.mu.Lock()
		delete(n.timers, tenantID)
		closed := n.closed
		n.mu.Unlock()
		if !closed {
			n.QuietEnded(tenantID)
		}
	})
}

// QuietEnded sends the notices a person's quiet hours held, if they have
// ended. The timer calls it; a check may too.
func (n *Notifier) QuietEnded(tenantID string) {
	if n == nil || n.isClosed() {
		return
	}
	s, err := n.o.Install.Store(tenantID)
	if err != nil {
		n.logf("notices: opening tenant %s for its held notices: %v", tenantID, err)
		return
	}
	defer s.Close()
	ctx := context.Background()
	p, err := n.personOf(ctx, s)
	if err != nil {
		n.logf("notices: tenant %s: reading the settings for its held notices: %v", tenantID, err)
		return
	}
	now := n.now()
	if p.quiet.In(now) { // the hours changed: wait for their new end
		n.armQuietEnd(tenantID, p.quiet.Ends(now))
		return
	}
	n.flushHeld(ctx, s, p, now)
}

// flushHeld sends what quiet hours held, now that they have ended: each
// chat's one held notice, by the rules as they stand now.
func (n *Notifier) flushHeld(ctx context.Context, s *tenant.Store, p person, now time.Time) {
	if p.quiet.In(now) {
		return
	}
	rows, err := s.DB().QueryContext(ctx, "SELECT chat_id, kind FROM notify_held ORDER BY held_at")
	if err != nil {
		n.logf("notices: tenant %s: reading the held notices: %v", s.TenantID(), err)
		return
	}
	var held []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ChatID, &e.Kind); err == nil {
			held = append(held, e)
		}
	}
	rows.Close()
	for _, e := range held {
		if _, err := s.DB().ExecContext(ctx, "DELETE FROM notify_held WHERE chat_id = ?", e.ChatID); err != nil {
			n.logf("notices: tenant %s: taking a held notice away: %v", s.TenantID(), err)
			continue
		}
		e.RequestID = "notify-held"
		if why := n.decide(ctx, s, e, true); why != "" && why != skipNoDevice && why != skipOff {
			n.logf("notices: tenant %s: a held %s notice was not sent: %s", s.TenantID(), e.Kind, why)
		}
	}
}

// Notice is what one notice says: its kind, the chat it opens, and the
// chat's title when it may show.
type Notice struct {
	Kind      Kind
	ChatID    string
	ChatTitle string
}

// Payload is the JSON Apple's service is sent for a notice. The app reads
// keystone_kind and chat_id; aps is Apple's.
func (nt Notice) Payload() []byte {
	alert := map[string]string{"title": Words[nt.Kind]}
	if nt.ChatTitle != "" {
		alert["body"] = nt.ChatTitle
	}
	aps := map[string]any{"alert": alert, "sound": "default", "thread-id": nt.ChatID}
	if nt.Kind == KindApproval {
		aps["interruption-level"] = "time-sensitive"
	}
	if nt.ChatID == "" {
		aps["thread-id"] = "keystone-" + string(nt.Kind)
	}
	body := map[string]any{"aps": aps, "keystone_kind": string(nt.Kind)}
	if nt.ChatID != "" {
		body["chat_id"] = nt.ChatID
	}
	raw, _ := json.Marshal(body)
	return raw
}

// Outcome is how one send went, for the device row and the routes.
type Outcome struct {
	Device string `json:"device"`
	// Outcome is sent, refused (Apple said no; Reason says why), gone (the
	// device was removed) or failed (no answer).
	Outcome string `json:"outcome"`
	Status  int    `json:"status,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// sendAll sends a notice to each device in the background.
func (n *Notifier) sendAll(tenantID string, key Key, nt Notice, devices []Device, requestID string) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.wg.Add(1)
	n.mu.Unlock()
	go func() {
		defer n.wg.Done()
		s, err := n.o.Install.Store(tenantID)
		if err != nil {
			n.logf("notices: opening tenant %s to send: %v", tenantID, err)
			return
		}
		defer s.Close()
		for _, d := range devices {
			n.sendOne(context.Background(), s, key, nt, d, requestID)
		}
	}()
}

func newRequestID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "notify-" + hex.EncodeToString(b)
}

// sendOne sends one notice to one device, with its two entries in the
// person's audit log: the kind and the device before, the outcome after,
// never the words, the token or the key. A device Apple says is gone is
// removed.
func (n *Notifier) sendOne(ctx context.Context, s *tenant.Store, key Key, nt Notice, d Device, requestID string) Outcome {
	if requestID == "" {
		requestID = newRequestID()
	}
	out := Outcome{Device: d.ID}
	sent, _ := json.Marshal(map[string]string{"kind": string(nt.Kind), "device": d.ID, "environment": d.Environment})
	entry := audit.Entry{Kind: audit.KindTool, RequestID: requestID, Actor: Actor, Action: ActionSend, Outcome: audit.OutcomeStarted, Sent: string(sent)}
	if _, err := audit.Append(context.WithoutCancel(ctx), s, entry, d.token); err != nil {
		n.logf("notices: %s tenant %s: the send could not be recorded, so it was not made: %v", requestID, s.TenantID(), err)
		out.Outcome = "failed"
		return out
	}
	began := n.now()
	a, err := n.pushWithRenew(ctx, key, Push{
		Environment: d.Environment, Token: d.token, Topic: d.Topic, CollapseID: collapseID(nt), Payload: nt.Payload(),
	})
	entry.Sent, entry.DurationMS = "", max(0, n.now().Sub(began).Milliseconds())
	switch {
	case err != nil:
		entry.Outcome, out.Outcome = audit.OutcomeError, "failed"
		n.logf("notices: %s tenant %s: device %s: no answer from Apple's push service: %v", requestID, s.TenantID(), d.ID, err)
	case a.Status == http.StatusOK:
		entry.Outcome, out.Outcome = audit.OutcomeOK, "sent"
	case a.Gone():
		entry.Outcome, out.Outcome = audit.OutcomeRefused, "gone"
	default:
		entry.Outcome, out.Outcome = audit.OutcomeRefused, "refused"
	}
	out.Status, out.Reason = a.Status, a.Reason
	received, _ := json.Marshal(map[string]any{"status": a.Status, "reason": a.Reason, "outcome": out.Outcome})
	entry.Received = string(received)
	if _, err := audit.Append(context.WithoutCancel(ctx), s, entry, d.token); err != nil {
		n.logf("notices: %s tenant %s: the send's end could not be recorded: %v", requestID, s.TenantID(), err)
	}
	n.noteProblem(ctx, s, out)
	if out.Outcome == "gone" {
		if err := RemoveDevice(ctx, s, d.ID); err != nil && !errors.Is(err, ErrNoDevice) {
			n.logf("notices: %s tenant %s: removing device %s, which Apple says is gone: %v", requestID, s.TenantID(), d.ID, err)
		}
		return out
	}
	if err := noteSent(ctx, s, d.ID, out.Outcome, n.now()); err != nil {
		n.logf("notices: %s tenant %s: noting the send to device %s: %v", requestID, s.TenantID(), d.ID, err)
	}
	return out
}

// ProblemSend is the problem of notices that did not reach Apple's service,
// or that it refused (P22-08).
const ProblemSend = "notify.send"

// noteProblem puts a send that failed on the person's list of problems, and
// takes it off when one goes through again.
func (n *Notifier) noteProblem(ctx context.Context, s *tenant.Store, out Outcome) {
	var err error
	switch out.Outcome {
	case "sent":
		_, err = problems.End(ctx, s, ProblemSend, n.now())
	case "failed":
		err = problems.Raise(ctx, s, ProblemSend, "A notice did not reach your phone: Apple's push service did not answer.", "", n.now())
	case "refused":
		err = problems.Raise(ctx, s, ProblemSend, "A notice did not reach your phone: Apple's push service refused it. "+out.Reason, "", n.now())
	}
	if err != nil {
		n.logf("notices: tenant %s: noting a send on the problems list: %v", s.TenantID(), err)
	}
}

// pushWithRenew sends with the install's token, and once more with a new
// one when Apple says the token expired.
func (n *Notifier) pushWithRenew(ctx context.Context, key Key, p Push) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, n.o.Config.SendTimeout)
	defer cancel()
	tok, err := n.sign.tokenFor(key, n.now(), false)
	if err != nil {
		return Answer{}, err
	}
	a, err := push(ctx, n.client, tok, p)
	if err == nil && a.expired() {
		if tok, err = n.sign.tokenFor(key, n.now(), true); err != nil {
			return Answer{}, err
		}
		a, err = push(ctx, n.client, tok, p)
	}
	return a, err
}

// collapseID makes a later notice of a chat replace the one before it on
// the phone. Apple takes 64 bytes at most.
func collapseID(nt Notice) string {
	id := "keystone-" + nt.ChatID
	if nt.ChatID == "" {
		id = "keystone-" + string(nt.Kind)
	}
	if len(id) > 64 {
		id = id[:64]
	}
	return id
}

// ErrNotReady says no test notice can go: the install has no key.
var ErrNotReady = errors.New("the install has no APNs key yet, so no notice can be sent: the owner stores it with tools/tenant notify key")

// Test sends one test notice to one device, now, whatever the person's
// rules say, and waits for Apple's answer.
func (n *Notifier) Test(ctx context.Context, s *tenant.Store, deviceID, requestID string) (Outcome, error) {
	d, err := GetDevice(ctx, s, deviceID, n.now(), n.o.Config.OpenFor)
	if err != nil {
		return Outcome{}, err
	}
	key, err := LoadKey(n.o.Install)
	if errors.Is(err, ErrNoKey) {
		return Outcome{}, ErrNotReady
	}
	if err != nil {
		return Outcome{}, err
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return Outcome{}, errors.New("the server is stopping")
	}
	n.wg.Add(1)
	n.mu.Unlock()
	defer n.wg.Done()
	return n.sendOne(ctx, s, key, Notice{Kind: KindTest}, d, requestID), nil
}
