package signin

import (
	"time"

	"keystone/internal/tenant"
)

// The list of signed-in devices (P2-07): the person's open sessions, a way
// to end one or all the others, and the password changed by the person who
// has it. Everything here is asked by a person who is signed in, on their
// own store.

// Sessions lists the tenant's open sessions, the last used first. None of
// them carries its token, which is kept nowhere.
func Sessions(s *tenant.Store) ([]Session, error) {
	rows, err := s.DB().Query(`SELECT id, method, created_at, expires_at, device, last_seen_at FROM signin_sessions
		WHERE expires_at > ? ORDER BY max(last_seen_at, created_at) DESC, id`, stamp(now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		one := Session{TenantID: s.TenantID()}
		var created, expires, seen string
		if err := rows.Scan(&one.ID, &one.Method, &created, &expires, &one.Device, &seen); err != nil {
			return nil, err
		}
		if one.Created, err = time.Parse(stampLayout, created); err != nil {
			return nil, err
		}
		if one.Expires, err = time.Parse(stampLayout, expires); err != nil {
			return nil, err
		}
		if seen != "" {
			if one.Seen, err = time.Parse(stampLayout, seen); err != nil {
				return nil, err
			}
		}
		out = append(out, one)
	}
	return out, rows.Err()
}

// Seen notes that a session is in use on device, when it was last noted
// longer ago than Options.SeenEvery. It keeps the first device a session
// was seen on: a session does not move.
func Seen(s *tenant.Store, sess Session, device string, o Options) error {
	t := now()
	if !sess.Seen.IsZero() && t.Sub(sess.Seen) < o.SeenEvery {
		return nil
	}
	_, err := s.DB().Exec("UPDATE signin_sessions SET last_seen_at = ?, device = CASE WHEN device = '' THEN ? ELSE device END WHERE id = ?",
		stamp(t), device, sess.ID)
	return err
}

// EndSession ends one of the tenant's sessions by its id. ErrNoSession says
// the tenant has none with it.
func EndSession(s *tenant.Store, id string) error {
	n, err := ended(s, "id = ?", id)
	if err == nil && n == 0 {
		return ErrNoSession
	}
	return err
}

// EndOthers ends every session of the tenant's but the one named keep, and
// says how many.
func EndOthers(s *tenant.Store, keep string) (int, error) {
	return ended(s, "id <> ?", keep)
}

func ended(s *tenant.Store, where, id string) (int, error) {
	res, err := s.DB().Exec("DELETE FROM signin_sessions WHERE "+where, id)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ChangePassword replaces the tenant's password with a new one, for a
// person who is signed in with the session named keep, and ends every
// other session. The password they have now is asked for, and a wrong one
// is counted as at the door: a session left open on a borrowed computer
// cannot take the account. A tenant with no password, who signs in another
// way, sets their first with current empty.
func ChangePassword(s *tenant.Store, keep, current, next string, o Options) error {
	if err := CheckPasswordRules(next, o); err != nil {
		return err
	}
	has, err := HasPassword(s)
	if err != nil {
		return err
	}
	if has {
		if err := provePassword(s, current, o, now()); err != nil {
			return err
		}
	}
	return setPassword(s, next, keep, o)
}
