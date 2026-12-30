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
	a, clean, connected, err := o.GoogleReader(ctx, s, google.Calendar)
	if err != nil || !connected {
		return nil, connected, err
	}
	ctx, cancel := context.WithTimeout(ctx, o.Google.Timeout)
	defer cancel()
	list, err = google.Agenda(ctx, a, from, to, agendaMost)
	return list, true, clean(err)
}

// GoogleReader is a person's own Gmail or Calendar as Keystone's own code
// reads it by itself, for the brief and the signal inbox (P22-10). connected
// is false when they have not connected it or have switched it off. clean
// takes every token out of an error's words, and passes nil on.
func (o Options) GoogleReader(ctx context.Context, s *tenant.Store, want google.Service) (a google.API, clean func(error) error, connected bool, err error) {
	k, err := Get(ctx, s, string(want))
	if errors.Is(err, ErrNotFound) {
		return a, nil, false, nil
	}
	if err != nil {
		return a, nil, false, err
	}
	if svc, ok := googleService(k.Connector); !ok || svc != want || !k.Enabled {
		return a, nil, false, nil
	}
	r, err := o.reachFor(s, k.Connector)
	if err != nil {
		return a, nil, true, err
	}
	return o.googleAPI(r), func(err error) error {
		if err == nil {
			return nil
		}
		return errors.New(strings.TrimSpace(r.redactText(err.Error())))
	}, true, nil
}
