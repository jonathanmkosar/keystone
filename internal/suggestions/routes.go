package suggestions

import (
	"net/http"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/settings"
)

// Options are what the route runs with.
type Options struct {
	Sources
	// Log is the server's own log. Nil means none.
	Log *api.Log
	// Now is the clock. Nil means the machine's.
	Now func() time.Time
}

// Routes returns the one route. It acts for the signed-in person, on the
// store the shell hands it, so a person is offered what is theirs and
// nothing of anyone else's (fixed rule 1).
func Routes(o Options) []api.Route {
	return []api.Route{
		{
			Method: "GET", Path: api.Prefix + "suggestions", Handle: o.list,
			Summary: "The quick buttons under the new chat's composer, in the order they are drawn, at most interface.suggestions_max: " +
				"what needs you (a connector whose sign-in is gone, a scheduled run that failed today or waits for your answer), " +
				"a scheduled task to run now, the chat to carry on, and the standing ones for what is set up. " +
				"They are picked by rules over what Keystone already keeps, with no model call. " +
				"Each says what pressing it does: open a path of the app, run a schedule, open a chat, put words in the composer, or turn Research on. None sends a message. " +
				"With the install's switch or your own off, on is false and there are none.",
			Reply: Reply{},
		},
	}
}

func (o Options) list(w http.ResponseWriter, r *http.Request, c api.Call) {
	reg, err := settings.Registry()
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	now := time.Now()
	if o.Now != nil {
		now = o.Now()
	}
	reply, problems, err := Read(r.Context(), c.Store, reg, o.Sources, now)
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	for _, p := range problems {
		o.Log.Printf("%s %s %s: not offered: %v", c.RequestID, r.Method, r.URL.Path, p) // a nil log writes nothing
	}
	api.WriteJSON(w, http.StatusOK, reply)
}

func (o Options) fail(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	o.Log.Printf("%s %s %s: %v", c.RequestID, r.Method, r.URL.Path, err)
	api.Error(w, r, http.StatusInternalServerError, "failed", "the suggestions could not be read")
}
