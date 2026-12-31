package adminapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/backup"
	"keystone/internal/nightly"
)

// Nightly backups (P13-06, decision 1130), under /api/v1/admin/backups.
// What is changed here is the install's settings, through the same view as
// Settings, so each change is in the admin's log with its old and new value.

// BackupOptions is what these routes run with.
type BackupOptions struct {
	View *adminview.View
	// Keeper makes the backups.
	Keeper *nightly.Keeper
	Log    *api.Log
}

// BackupsBody changes how nightly backups are made. What is left out stays.
type BackupsBody struct {
	// Folder is the whole path of a folder that is there. Empty switches
	// nightly backups off.
	Folder *string `json:"folder,omitempty"`
	// At is a time of day, such as 03:00.
	At *string `json:"at,omitempty"`
	// Keep is how many days are kept.
	Keep *int `json:"keep,omitempty"`
}

// BackupKeyReply answers POST /api/v1/admin/backups/key.
type BackupKeyReply struct {
	// PrivateKey opens every backup made from now on. It is said this once
	// and stored nowhere.
	PrivateKey string         `json:"private_key"`
	Backups    nightly.Status `json:"backups"`
}

type backupHandlers struct{ o BackupOptions }

// BackupRoutes returns the routes of nightly backups.
func BackupRoutes(o BackupOptions) []api.Route {
	const path = api.AdminPrefix + "backups"
	h := backupHandlers{o}
	return []api.Route{
		{Method: "GET", Path: path, Admin: true, Handle: h.status, Reply: nightly.Status{},
			Summary: "How nightly backups stand: the folder, whether there is a key, the time, how many days are kept, when everyone was last backed up and what went wrong last."},
		{Method: "PUT", Path: path, Admin: true, Handle: h.change, Body: BackupsBody{}, Reply: nightly.Status{},
			Summary: "Set the folder nightly backups go to, the time of day and how many days are kept. 400 bad_folder says why a folder cannot be used. An empty folder switches them off."},
		{Method: "POST", Path: path + "/key", Admin: true, Handle: h.key, Reply: BackupKeyReply{},
			Summary: "Make a new key for nightly backups. Keystone keeps the public half, which only seals. The private half, which opens them, is answered this once and stored nowhere. Backups made before stay sealed to the key they were made with."},
		{Method: "POST", Path: path + "/run", Admin: true, Handle: h.run, Reply: nightly.Status{},
			Summary: "Back everyone up now. It answers at once; read the status to see how it went. 409 off before there is a folder and a key, 409 running while one is being made."},
	}
}

// allowed checks the admin account, as every read through the view does.
func (h backupHandlers) allowed(w http.ResponseWriter, r *http.Request, c api.Call) bool {
	if !signedIn(w, r, c) {
		return false
	}
	if err := h.o.View.Check(asker(r, c)); err != nil {
		h.fail(w, r, c, err)
		return false
	}
	return true
}

func (h backupHandlers) fail(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, adminview.ErrNotAdmin):
		api.Error(w, r, http.StatusUnauthorized, "no_session", "sign in first")
	case errors.Is(err, nightly.ErrOff):
		api.Error(w, r, http.StatusConflict, "off", err.Error())
	case errors.Is(err, nightly.ErrRunning):
		api.Error(w, r, http.StatusConflict, "running", err.Error())
	default:
		h.o.Log.Printf("%s nightly backups failed: %v", c.RequestID, err)
		api.Error(w, r, http.StatusInternalServerError, "failed", "nightly backups could not be read or changed")
	}
}

func (h backupHandlers) status(w http.ResponseWriter, r *http.Request, c api.Call) {
	if h.allowed(w, r, c) {
		api.WriteJSON(w, http.StatusOK, h.o.Keeper.Status())
	}
}

func (h backupHandlers) change(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !h.allowed(w, r, c) {
		return
	}
	var b BackupsBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	set := [][2]string{}
	if b.Folder != nil {
		if *b.Folder != "" {
			if err := h.o.Keeper.CheckFolder(*b.Folder); err != nil {
				api.Error(w, r, http.StatusBadRequest, "bad_folder", err.Error())
				return
			}
		}
		set = append(set, [2]string{nightly.KeyFolder, *b.Folder})
	}
	if b.At != nil {
		if _, ok := nightly.Minutes(*b.At); !ok {
			api.Error(w, r, http.StatusBadRequest, "bad_time", "write the time like 03:00")
			return
		}
		set = append(set, [2]string{nightly.KeyAt, *b.At})
	}
	if b.Keep != nil {
		if *b.Keep < 1 {
			api.Error(w, r, http.StatusBadRequest, "bad_keep", "keep at least one day")
			return
		}
		set = append(set, [2]string{nightly.KeyKeep, strconv.Itoa(*b.Keep)})
	}
	for _, kv := range set {
		if err := h.set(r.Context(), r, c, kv[0], kv[1]); err != nil {
			h.fail(w, r, c, err)
			return
		}
	}
	api.WriteJSON(w, http.StatusOK, h.o.Keeper.Status())
}

func (h backupHandlers) set(ctx context.Context, r *http.Request, c api.Call, key, value string) error {
	_, _, err := h.o.View.ChangeInstallSetting(ctx, asker(r, c), key, value, false)
	return err
}

func (h backupHandlers) key(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !h.allowed(w, r, c) {
		return
	}
	public, private, err := backup.NewKey()
	if err == nil {
		err = h.set(r.Context(), r, c, nightly.KeyPublic, public)
	}
	if err != nil {
		h.fail(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, BackupKeyReply{PrivateKey: private, Backups: h.o.Keeper.Status()})
}

func (h backupHandlers) run(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !h.allowed(w, r, c) {
		return
	}
	if err := h.o.Keeper.RunSoon(); err != nil {
		h.fail(w, r, c, err)
		return
	}
	st := h.o.Keeper.Status()
	st.Running = true // it was just started, and may not have begun yet
	api.WriteJSON(w, http.StatusOK, st)
}
