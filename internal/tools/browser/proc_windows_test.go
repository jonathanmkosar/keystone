//go:build windows

package browser

import (
	"slices"
	"strings"
	"testing"
)

func TestTheBrowserIsStartedWithoutACompatibilityLayer(t *testing.T) {
	got := browserEnv([]string{
		`PATH=C:\Windows`,
		"__COMPAT_LAYER=DetectorsAppHealth",
		"__compat_layer=RunAsInvoker",
		"NOT__COMPAT_LAYER=kept",
		"__COMPAT_LAYER_NOTE=kept",
		`=C:=C:\Windows`,
		"EMPTY=",
	})
	want := []string{
		`PATH=C:\Windows`,
		"NOT__COMPAT_LAYER=kept",
		"__COMPAT_LAYER_NOTE=kept",
		`=C:=C:\Windows`,
		"EMPTY=",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("browserEnv kept %q, want %q", got, want)
	}
}

// A Keystone started from a shell that carries the variable must still get
// its browser: with it handed on, Edge starts itself again and the pipe
// closes ("the browser has stopped").
func TestARealBrowserStartsWhenKeystoneCarriesACompatibilityLayer(t *testing.T) {
	t.Setenv(compatLayerVar, "DetectorsAppHealth")
	g, _, base := realRig(t)
	out, err := g.direct(OpenName, `{"url":"`+base+`/ferries"}`)
	if err != nil {
		t.Fatalf("opening a page gave %v", err)
	}
	if !strings.Contains(out, "“Ferries”") {
		t.Errorf("opening a page gave %q", out)
	}
}
