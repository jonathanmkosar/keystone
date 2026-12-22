package turn

import (
	"context"
	"fmt"
	"strings"

	"keystone/internal/models"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
)

// A skill's own model (P26, decision 1098). The person may name the model
// a skill's work is done on. From the step after the turn loads the skill,
// the turn's calls go to that model; when it cannot be used or does not
// answer, the same step goes to the turn's own route, which is the chat's
// model and the person's fallback chain, and the turn stays there. The
// chat's model does not change: the next message is answered as before.
//
// It is the person's pick, so it is held to what holds their pick in a
// chat: the admin's policy, and fixed rule 3. docs/architecture/skills.md.

// skillModel is what a turn has opened for its skills, and the models it
// has given up on.
type skillModel struct {
	name string
	on   opened
	gone map[string]bool
}

func (k *skillModel) drop(name string) {
	if k.gone == nil {
		k.gone = map[string]bool{}
	}
	k.gone[name], k.name = true, ""
}

// gaveUp says a call to the skill's model failed with nothing of its reply
// passed on, so the same step can go to the turn's own model.
func (k *skillModel) gaveUp(name string, out called) bool {
	if k.name == "" || k.name != name || out.err == nil || out.stopped || out.closing || len(out.partial.Blocks) > 0 {
		return false
	}
	k.drop(name)
	return true
}

// stepOn is the model a step is sent to: that of the newest skill the turn
// loaded that names one, when it can take the step, and otherwise own, the
// turn's. It is asked at every step: a turn that waited for an answer goes
// on where it was, and a chat may come to hold sensitive content meanwhile.
func (r *Runner) stepOn(ctx context.Context, s *tenant.Store, t row, k *skillModel, own opened) opened {
	name, err := skills.ModelFor(ctx, s, t.ID)
	if err != nil {
		r.logf("turns: %s turn %s: reading the model of a loaded skill, so the turn's own is used: %v", t.requestID, t.ID, err)
		return own
	}
	if name == "" || name == own.m.Name || k.gone[name] {
		k.name = ""
		return own
	}
	if k.name != name {
		why := ""
		if k.on, why = r.openSkillModel(ctx, s, t, name, own.m); why != "" {
			r.logf("turns: %s turn %s: the skill's model %s is not used: %s", t.requestID, t.ID, name, why)
			k.drop(name)
			return own
		}
		k.name = name
	}
	// Fixed rule 3, as the turn's own model would be asked: what it may
	// have been sent, its replies may repeat.
	if !k.on.m.MayReadSensitive() && r.sensitive(ctx, s, t, own.m.MayReadSensitive()) {
		r.logf("turns: %s turn %s: the skill's model %s is not used: the chat holds sensitive content", t.requestID, t.ID, name)
		k.drop(name)
		return own
	}
	return k.on
}

// openSkillModel opens a skill's model for a step, or says why it cannot
// take one.
func (r *Runner) openSkillModel(ctx context.Context, s *tenant.Store, t row, name string, own models.Model) (opened, string) {
	test, err := testtenant.IsTest(s)
	if err != nil {
		return opened{}, "the test tenant's mark could not be read"
	}
	if test {
		return opened{}, "the test tenant is answered by its recorded turns"
	}
	p, err := r.policy(ctx, s, false)
	if err != nil {
		return opened{}, "the admin's policy could not be read"
	}
	if refused := p.Refusal(name); refused != nil {
		return opened{}, refused.Code
	}
	t.alone = true
	m, provider, secrets, failure := r.routedChat(ctx, s, t, name)
	switch {
	case failure != nil:
		return opened{}, failure.Code
	case m.Name != name || !m.Has(models.CapTools):
		return opened{}, "it cannot use tools"
	case own.Has(models.CapVision) && !m.Has(models.CapVision) && t.media != nil && (t.media.current || t.media.earlier):
		return opened{}, "it cannot see the chat's images"
	}
	return opened{m, provider, secrets}, ""
}

// skillModelNamed says why a skill cannot be given a model: it is not one
// of the person's that can use tools, or their admin does not let them
// pick it. had is the model it has, which stands as it is.
func (r *Runner) skillModelNamed(ctx context.Context, s *tenant.Store, named *string, had string) error {
	if named == nil || strings.TrimSpace(*named) == "" || strings.TrimSpace(*named) == had {
		return nil
	}
	name := strings.TrimSpace(*named)
	if err := r.setup(); err != nil {
		return err
	}
	usable, err := r.candidates(ctx, s)
	if err != nil {
		return err
	}
	found := false
	for _, m := range usable {
		found = found || (m.Name == name && m.Has(models.CapTools))
	}
	if !found {
		return fmt.Errorf("%w: there is no model called “%s” that can use tools", skills.ErrInvalid, name)
	}
	p, err := r.PolicyFor(ctx, s)
	if err != nil {
		return err
	}
	if refused := p.Refusal(name); refused != nil {
		return fmt.Errorf("%w: %s", skills.ErrInvalid, refused.Message)
	}
	return nil
}
