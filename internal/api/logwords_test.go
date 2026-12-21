package api

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"keystone/internal/seam"
)

// TestTheLogRepeatsNoProvidersWords is P15-05's fix: what a provider said is
// in no line, whether the log was told of it or an error in the line carries
// it, and the line says which kind of failure it was.
func TestTheLogRepeatsNoProvidersWords(t *testing.T) {
	var out bytes.Buffer
	l := NewLog(&out)
	line := func(format string, args ...any) string {
		out.Reset()
		l.Printf(format, args...)
		return out.String()
	}

	said := "cannot read:\nthe tide is low at six"
	l.Withhold(seam.ErrInvalid, said)
	l.Withhold(seam.ErrInvalid, "the tide is low at six")
	if got := line("the title of chat c1: %s", said); strings.Contains(got, "tide") || !strings.Contains(got, "the title of chat c1: (invalid;") {
		t.Errorf("a line repeats what the log was told a provider said: %s", got)
	}
	// Joined into other words before it is logged, as the callers do.
	if got := line("not made: %v", errors.New("the call failed: "+said)); strings.Contains(got, "tide") {
		t.Errorf("a line repeats a provider's words inside another error: %s", got)
	}
	// Never told, and carried by an error of the line's own.
	failed := fmt.Errorf("searching: %w", &seam.Error{Kind: seam.ErrUnavailable, Message: "no page on harbour lanterns"})
	if got := line("recall: %v", failed); strings.Contains(got, "lanterns") || !strings.Contains(got, "unavailable") {
		t.Errorf("a line repeats a provider's words from an error: %s", got)
	}

	// Keystone's own words, and every other line, are left as they are.
	l.Withhold(seam.ErrSpendCap, "The monthly cap is reached.")
	l.Withhold(seam.ErrOther, "no")
	for _, want := range []string{"The monthly cap is reached.", "no model named quay-1", "404 in 3ms"} {
		if got := line("%s", want); !strings.Contains(got, want) {
			t.Errorf("the log changed a line that holds no provider's words: %q became %s", want, got)
		}
	}
	for i := 0; i < 3*saidKept; i++ {
		l.Withhold(seam.ErrOther, fmt.Sprintf("failure number %d", i))
	}
	if len(l.said) != saidKept {
		t.Errorf("the log keeps %d of what providers said, want %d", len(l.said), saidKept)
	}
	var none *Log
	none.Withhold(seam.ErrOther, "nothing is kept by no log")
	none.Printf("nothing")
}
