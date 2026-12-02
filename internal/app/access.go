package app

import (
	"github.com/jonathanmkosar/keystone/internal/access"
	"github.com/jonathanmkosar/keystone/internal/api"
)

// accessVerifier returns what checks Cloudflare Access tokens at the door
// (P2-06), or nil when sign-in through Access is off. A caller's own
// verifier wins. Otherwise one is made from the signin.access settings
// when the switch is on; a switch that is on with the team domain or the
// audience tag missing is noted in the server's log and leaves Access off,
// so a half-filled setting never stops the server or opens the door.
func (c Config) accessVerifier(log *api.Log) *access.Verifier {
	if c.AccessVerifier != nil {
		return c.AccessVerifier
	}
	if !c.Access.Enabled {
		return nil
	}
	v, err := access.New(c.Access)
	if err != nil {
		log.Printf("sign-in through Cloudflare Access is switched on and cannot run, so it is off: %v", err)
		return nil
	}
	return v
}
