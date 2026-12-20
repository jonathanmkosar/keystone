package tenant

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// The install's view sets in keystone.json (P15-04): "view_sets", an object
// of a set's name to the ids of the views it gives. This package reads no
// setting and knows no view: it keeps the object, and internal/views says
// what it means.
//
// Like the install's setting values (installvalues.go), each read takes
// keystone.json from disk, so a set another process changed is seen, and
// each write reads the file again first, changes only this object, and
// keeps every other field as it is on disk.

// ViewSetsField is the field of keystone.json the view sets are kept in.
const ViewSetsField = "view_sets"

// ViewSets returns the view sets as keystone.json holds them now. A missing
// object is empty.
func (in *Install) ViewSets() (map[string][]string, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.readViewSets()
}

// ChangeViewSets changes the view sets: change is given the object as
// keystone.json holds it now and changes it in place. The file is written
// only when change returns nil; the rest of it is kept as it is on disk.
func (in *Install) ChangeViewSets(change func(map[string][]string) error) error {
	in.mu.Lock()
	defer in.mu.Unlock()
	sets, err := in.readViewSets()
	if err != nil {
		return err
	}
	if err := change(sets); err != nil {
		return err
	}
	raw, err := json.Marshal(sets)
	if err != nil {
		return err
	}
	had, kept := in.other[ViewSetsField]
	in.other[ViewSetsField] = raw
	if err := in.save(); err != nil {
		if kept {
			in.other[ViewSetsField] = had
		} else {
			delete(in.other, ViewSetsField)
		}
		return err
	}
	return nil
}

// readViewSets reads the object from keystone.json on disk, and keeps what
// it read in in.other, so a save writes it back. The caller holds in.mu.
func (in *Install) readViewSets() (map[string][]string, error) {
	sets := map[string][]string{}
	raw, err := os.ReadFile(filepath.Join(in.dir, registryFile))
	if errors.Is(err, os.ErrNotExist) {
		return sets, nil
	}
	if err != nil {
		return nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", registryFile, err)
	}
	// Fields another program wrote since the install was opened are kept
	// by the next save. The tenant list and the version are this package's.
	for k, v := range all {
		if k != "tenants" && k != "version" {
			in.other[k] = v
		}
	}
	v, ok := all[ViewSetsField]
	if !ok || string(v) == "null" {
		delete(in.other, ViewSetsField)
		return sets, nil
	}
	if err := json.Unmarshal(v, &sets); err != nil {
		return nil, fmt.Errorf("%s: %s: %w", registryFile, ViewSetsField, err)
	}
	in.other[ViewSetsField] = v
	return sets, nil
}
