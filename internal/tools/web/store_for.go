package web

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// The admin's providers for one person (P7-09). Each of the admin's
// providers is for everyone (a general provider) or for one person (a
// person provider): Provider.For, kept in data/admin/search.db as the
// column for_whom, added here when the file is opened, as P7-07 added
// trusted. An install made before reads every provider as for everyone.
//
// Each of the admin's providers also counts its searches and cost for each
// person by month, in search_person_counts, so a person sees their own use
// of the admin's providers and the admin sees each person's.

// ForEveryone is Provider.For of a general provider.
const ForEveryone = "everyone"

// installForSchema is what P7-09 adds to data/admin/search.db beside the
// for_whom column.
const installForSchema = `
CREATE TABLE IF NOT EXISTS search_person_counts (
	name        TEXT NOT NULL,
	person      TEXT NOT NULL,
	month       TEXT NOT NULL,
	searches    INTEGER NOT NULL DEFAULT 0,
	cost_micros INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (name, person, month)
);`

// installFor adds the for_whom column to the install's search_providers
// when it does not have it yet, and the per-person counts.
func installFor(db *sql.DB) error {
	has, err := hasColumn(db, "search_providers", "for_whom")
	if err != nil {
		return err
	}
	if !has {
		if _, err := db.Exec("ALTER TABLE search_providers ADD COLUMN for_whom TEXT NOT NULL DEFAULT '" + ForEveryone + "'"); err != nil {
			return err
		}
	}
	_, err = db.Exec(installForSchema)
	return err
}

func hasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// readFor fills in Provider.For of the install's providers, which list
// reads without it, since a person's database has no such column.
func readFor(ctx context.Context, db *sql.DB, list []Provider) error {
	if db == nil || len(list) == 0 {
		return nil
	}
	rows, err := db.QueryContext(ctx, "SELECT name, for_whom FROM search_providers")
	if err != nil {
		return err
	}
	defer rows.Close()
	who := map[string]string{}
	for rows.Next() {
		var name, f string
		if err := rows.Scan(&name, &f); err != nil {
			return err
		}
		who[name] = f
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		list[i].For = who[list[i].Name]
		if list[i].For == "" {
			list[i].For = ForEveryone
		}
	}
	return nil
}

// writeFor keeps an install provider's for_whom.
func writeFor(ctx context.Context, db *sql.DB, pr Provider) error {
	_, err := db.ExecContext(ctx, "UPDATE search_providers SET for_whom = ? WHERE name = ?", pr.For, pr.Name)
	return err
}

// keepFor gives an install provider being updated with no for the one it
// has, so an update that does not name who it is for (a screen that only
// switches it off, say) never makes a provider for one person general.
func (ps *Providers) keepFor(ctx context.Context, db *sql.DB, pr Provider) (Provider, error) {
	if ps.place.group != GroupInstall || pr.For != "" {
		return pr, nil
	}
	err := db.QueryRowContext(ctx, "SELECT for_whom FROM search_providers WHERE name = ?", pr.Name).Scan(&pr.For)
	return pr, err
}

// errOwnFor is why a person's own provider cannot carry a for: it is
// theirs alone already.
var errOwnFor = errors.New("only the admin's search providers are for everyone or for one person; a person's own are theirs alone")

// checkFor checks Provider.For before an entry is kept, and returns the
// entry with it settled: a person's own carries none, and the admin's is
// for everyone (an empty for) or for one person of this install.
func (ps *Providers) checkFor(pr Provider) (Provider, error) {
	if ps.place.group != GroupInstall {
		if pr.For != "" {
			return pr, errOwnFor
		}
		return pr, nil
	}
	if pr.For == "" {
		pr.For = ForEveryone
	}
	if pr.For == ForEveryone {
		return pr, nil
	}
	if ps.persons == nil || !contains(ps.persons(), pr.For) {
		return pr, fmt.Errorf("a search provider for one person names a person of this install by their id, or is for %s", ForEveryone)
	}
	return pr, nil
}

// personCount adds one search of an install provider by one person, and
// what it cost, to their month.
func (p place) personCount(ctx context.Context, name, person string, now time.Time, cost int64) error {
	return p.use(ctx, true, func(db *sql.DB) error {
		_, err := db.ExecContext(ctx, `INSERT INTO search_person_counts(name, person, month, searches, cost_micros) VALUES(?, ?, ?, 1, ?)
			ON CONFLICT(name, person, month) DO UPDATE SET searches = searches + 1, cost_micros = cost_micros + excluded.cost_micros`,
			name, person, month(now), cost)
		return err
	})
}

// PersonCounts is each of the admin's providers' searches and cost in the
// month of the time given, by person: name, then person's id. The admin's
// Operations shows it (P7-08).
func (in *Install) PersonCounts(ctx context.Context, at time.Time) (map[string]map[string]Count, error) {
	out := map[string]map[string]Count{}
	err := in.place.use(ctx, false, func(db *sql.DB) error {
		if db == nil {
			return nil
		}
		rows, err := db.QueryContext(ctx, "SELECT name, person, searches, cost_micros FROM search_person_counts WHERE month = ?", month(at))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name, person string
			var c Count
			if err := rows.Scan(&name, &person, &c.Searches, &c.CostMicros); err != nil {
				return err
			}
			if out[name] == nil {
				out[name] = map[string]Count{}
			}
			out[name][person] = c
		}
		return rows.Err()
	})
	return out, err
}

// For returns the admin's providers for one person only, as the admin's
// screens show them: A person → Web search (P7-08).
func (in *Install) For(ctx context.Context, personID string) ([]View, error) {
	all, err := in.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []View
	for _, v := range all {
		if v.For == personID {
			out = append(out, v)
		}
	}
	return out, nil
}
