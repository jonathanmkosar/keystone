package operations

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"keystone/internal/api"
	"keystone/internal/problems"
	"keystone/internal/schedules"
	"keystone/internal/tenant"
	"keystone/settings"
)

// Options are what the routes run with.
type Options struct {
	// Schedules lists a person's schedules: the scheduler's List. Nil
	// shows none.
	Schedules func(ctx context.Context, s *tenant.Store) (schedules.SchedulesReply, error)
	// Log is the server's own log. Nil means none.
	Log *api.Log
	// Now is the clock. Nil means the machine's.
	Now func() time.Time
}

// Routes returns Operations' routes. Each acts for the signed-in
// person, on the store the shell hands it, so a person sees their own
// tenant and no one else's (fixed rule 1).
func Routes(o Options) []api.Route {
	return []api.Route{
		{
			Method: "GET", Path: api.Prefix + "operations", Handle: o.report,
			Summary: "Operations and Monitor: your background tasks and scheduled runs by state, with the newest, the stuck and the failed; " +
				"your schedules with their next and last runs; each model's calls, errors, refusals and median time over operations.health_window, with its last error; " +
				"your newest traces, each turn or run with its calls, tool steps, tokens, cost and outcome; " +
				"and every limit (the monthly cap, the memory reserve, the disk, your database, files and artifacts, and the budget of each run under way) " +
				"with its share used, its watch level and its trend.",
			Reply: Report{},
		},
		{
			Method: "GET", Path: api.Prefix + "operations/watch", Handle: o.watch,
			Summary: "The limits at or past their watch level, which the home screen shows a notice for. They are read as the Operations report reads them.",
			Reply:   WatchReply{},
		},
		{
			Method: "GET", Path: api.Prefix + "operations/tasks", Handle: o.tasks,
			Summary: "Every background task and scheduled run you have, across your chats, newest first, a page at a time (operations.tasks_page), with how many are in each state.",
			Query:   []api.Param{{Name: "before", Description: "The next of the page before. Absent for the newest page."}},
			Reply:   TasksPage{},
		},
		{
			Method: "DELETE", Path: api.Prefix + "operations/problems/{problem}", Handle: o.clearProblem,
			Summary: "Takes a problem off your list once you have seen it. It comes back if it happens again. Answers 204.",
		},
	}
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

func (o Options) report(w http.ResponseWriter, r *http.Request, c api.Call) {
	reg, err := settings.Registry()
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	rep, err := Read(r.Context(), c.Store, reg, Sources{Schedules: o.Schedules}, o.now())
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rep)
}

func (o Options) clearProblem(w http.ResponseWriter, r *http.Request, c api.Call) {
	ended, err := problems.End(r.Context(), c.Store, r.PathValue("problem"), o.now())
	switch {
	case err != nil:
		o.fail(w, r, c, err)
	case !ended:
		api.Error(w, r, http.StatusNotFound, "not_found", problems.ErrNotFound.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (o Options) watch(w http.ResponseWriter, r *http.Request, c api.Call) {
	reg, err := settings.Registry()
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	rep, err := Watch(r.Context(), c.Store, reg, o.now())
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rep)
}

func (o Options) tasks(w http.ResponseWriter, r *http.Request, c api.Call) {
	var before int64
	if v := r.URL.Query().Get("before"); v != "" {
		var err error
		if before, err = strconv.ParseInt(v, 10, 64); err != nil || before < 1 {
			api.Error(w, r, http.StatusBadRequest, "bad_request", "before is the next of a page of tasks")
			return
		}
	}
	reg, err := settings.Registry()
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	cfg, err := ReadSettings(r.Context(), c.Store, reg)
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	page, err := TasksBefore(r.Context(), c.Store, before, cfg.TasksPage)
	if err != nil {
		o.fail(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, page)
}

func (o Options) fail(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	o.Log.Printf("%s %s %s: %v", c.RequestID, r.Method, r.URL.Path, err) // a nil log writes nothing
	api.Error(w, r, http.StatusInternalServerError, "failed", "the operations report could not be read")
}
