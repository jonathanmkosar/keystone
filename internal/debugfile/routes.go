package debugfile

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
)

// Routes returns the debug file's one route. internal/app adds it to the
// one list. It is a person's route: the shell opens the store of the
// session's tenant, so the file is made from that person's chats alone.
func Routes(o Options) []api.Route {
	h := handlers{o: o, now: time.Now}
	return []api.Route{{
		Method: "GET", Path: api.Prefix + "chats/{id}/debug", Handle: h.file,
		Summary: "The chat's debug file, as a JSON file to save: every row Keystone holds about the chat and the chats its research tasks, sub-agents and background tasks worked in, as stored. It has the messages of every branch, each turn with what it was sent with and how it ended, what each model call was built from, and the audit log's entries with what each model call and tool call was sent and returned. Keys and tokens are taken out, a file's bytes and the person's location are left out, and the long records are kept from the newest back up to chats.debug_file_max_mb megabytes. An incognito chat has none.",
	}}
}

type handlers struct {
	o   Options
	now func() time.Time
}

func (h handlers) file(w http.ResponseWriter, r *http.Request, c api.Call) {
	id := r.PathValue("id")
	now := h.now()
	f, err := Build(r.Context(), c.Store.DB(), id, h.o, now)
	switch {
	case errors.Is(err, ErrNotFound):
		api.Error(w, r, http.StatusNotFound, "not_found", "there is no such chat")
		return
	case errors.Is(err, ErrIncognito):
		api.Error(w, r, http.StatusConflict, "incognito", "An incognito chat keeps no record, so it has no debug file.")
		return
	case err != nil:
		api.Error(w, r, http.StatusInternalServerError, "failed", "the debug file could not be made")
		return
	}
	body := Encode(f)
	head := w.Header()
	// It is a file to save and never a page: nothing in it is drawn or run.
	head.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	head.Set("Content-Type", "application/json")
	head.Set("Content-Length", strconv.Itoa(len(body)))
	head.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": Name(id, now)}))
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

// Name is the name a chat's debug file is saved under: the start of the
// chat's id and when the file was made.
func Name(chatID string, now time.Time) string {
	short := ""
	for _, r := range chatID {
		if len(short) == 8 {
			break
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			short += string(r)
		}
	}
	return "keystone-chat-" + short + "-debug-" + now.UTC().Format("20060102-150405") + ".json"
}
