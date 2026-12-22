package models

import "testing"

// An entry made from any provider on the list is one the registry takes, and
// no two providers share a name, an address or a key's name.
func TestAnEntryFromEachProviderIsTaken(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Providers() {
		m := Model{
			Name: "example-large", Label: "Example Large", Adapter: p.Adapter, Endpoint: p.Endpoint,
			ProviderModel: "example-large-1", Key: p.Key, ContextWindow: 200000, OutputLimit: 16000, Class: ClassHosted,
		}
		if err := Check(m); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
		if p.Label == "" {
			t.Errorf("%s has no label", p.Name)
		}
		for _, one := range []string{"name " + p.Name, "endpoint " + p.Endpoint, "key " + p.Key} {
			if seen[one] {
				t.Errorf("two providers have the %s", one)
			}
			seen[one] = true
		}
	}
}
