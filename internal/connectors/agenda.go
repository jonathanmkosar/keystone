package connectors

import (
	"context"
	"errors"
	"strings"
	"time"

	"keystone/internal/google"
	"keystone/internal/tenant"
)

// agendaMost is the most events one read of an agenda returns.
const agendaMost = 50

// Agenda reads the person's own Google Calendar from one time to another,
// for the morning brief (P22-09). connected is false when they have no
// calendar connected or have switched it off, and nothing is asked then. An
// error's words hold no token.
func (o Options) Agenda(ctx context.Context, s *tenant.Store, from, to time.Time) (list []google.Entry, connected bool, err error) {
	k, err := Get(ctx, s, string(google.Calendar))
	if errors.Is(err, ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if svc, ok := googleService(k.Connector); !ok || svc != google.Calendar || !k.Enabled {
		return nil, false, nil
	}
	r, err := o.reachFor(s, k.Connector)
	if err != nil {
		return nil, true, err
	}
	ctx, cancel := context.WithTimeout(ctx, o.Google.Timeout)
	defer cancel()
	list, err = google.Agenda(ctx, o.googleAPI(r), from, to, agendaMost)
	if err != nil {
		return nil, true, errors.New(strings.TrimSpace(r.redactText(err.Error())))
	}
	return list, true, nil
}
