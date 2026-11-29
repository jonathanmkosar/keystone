package connectors

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// What a person's routes show of the admin's connectors (P7-10): those the
// person gets, by name and state, with their tools so a policy can be set
// for each, and the person's own calls this month. Never a token, an
// address, a command, the limits' numbers or anyone else's use. A person
// changes none of them; they switch one off in a chat, and set the policy
// of each of its tools, as for their own.

// SharedRow is one of the admin's connectors as a person sees it.
type SharedRow struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	// For is everyone, or you for one the admin gave this person alone.
	For string `json:"for"`
	// Enabled says the admin has it switched on. One that is not offers
	// nothing.
	Enabled bool `json:"enabled"`
	// State is ready, cooling, out, failing or refused, and Back when one
	// that takes no calls is expected back.
	State sharedservice.StateName `json:"state"`
	Why   string                  `json:"why,omitempty"`
	Back  time.Time               `json:"back,omitzero"`
	// Calls are the person's own calls of it this month.
	Calls   int    `json:"calls"`
	Outside bool   `json:"outside"`
	Tools   []Tool `json:"tools"`
}

// Who a SharedRow is for.
const (
	ForEveryone = "everyone"
	ForYou      = "you"
)

// sharedRows returns the admin's connectors the person whose store s is
// gets. One that cannot be read leaves the list empty, and the person's own
// connectors still answer.
func (o Options) sharedRows(ctx context.Context, s *tenant.Store) []SharedRow {
	out := []SharedRow{}
	all, err := o.SharedFor(ctx, s)
	if err != nil {
		return out
	}
	for _, k := range all {
		kk := asKept(k)
		row := SharedRow{Name: k.Name, Label: kk.DisplayName(), For: ForEveryone, Enabled: k.Enabled, State: sharedservice.StateReady,
			Outside: k.Outside, Tools: kk.Tools}
		if k.For != sharedconnectors.ForEveryone {
			row.For = ForYou
		}
		if st, err := o.Standing(ctx, k); err == nil {
			row.State, row.Why, row.Back = st.State.Name(), st.State.Why, st.Back
			for _, u := range st.Use {
				if u.Person == s.TenantID() {
					row.Calls = u.Calls
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// reservedName answers 409 reserved when a person's own new connector
// would take the name of one of the admin's connectors they get. It
// reports whether it answered.
func (o Options) reservedName(w http.ResponseWriter, r *http.Request, s *tenant.Store, name string) bool {
	names, err := o.Reserved(r.Context(), s)
	if err != nil {
		failed(w, r)
		return true
	}
	if slices.Contains(names, name) {
		api.Error(w, r, http.StatusConflict, "reserved", ErrReserved.Error())
		return true
	}
	return false
}

// sharedMenu is the chat's tools menu rows for the admin's connectors the
// person gets, after their own.
func (o Options) sharedMenu(ctx context.Context, s *tenant.Store, switches map[string]bool) []ChatRow {
	var out []ChatRow
	all, err := o.SharedFor(ctx, s)
	if err != nil {
		return nil
	}
	for _, k := range all {
		on, set := switches[k.Name]
		out = append(out, ChatRow{Name: k.Name, Label: k.DisplayName(), Enabled: k.Enabled, On: k.Enabled && (!set || on), Switched: set,
			Tools: len(k.Tools), Shared: true})
	}
	return out
}

// SetSharedSwitch switches one of the admin's connectors on or off in one
// chat.
func SetSharedSwitch(ctx context.Context, s *tenant.Store, chatID, name string, on bool) error {
	_, err := s.DB().ExecContext(ctx, `INSERT INTO chat_shared_connectors(chat_id, connector, switched_on, updated_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(chat_id, connector) DO UPDATE SET switched_on = excluded.switched_on, updated_at = excluded.updated_at`, chatID, name, on, stamp())
	return err
}

// offersShared says the person gets one of the admin's connectors by this
// name.
func (o Options) offersShared(ctx context.Context, s *tenant.Store, name string) bool {
	all, err := o.SharedFor(ctx, s)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(all, func(k sharedconnectors.Kept) bool { return k.Name == name })
}
