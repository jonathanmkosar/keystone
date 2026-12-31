package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"keystone/internal/project"
	"keystone/settings"
)

// Voice mode (P10-02): the machine is a file of the web interface with a
// doc of its own.
func init() {
	componentDocs["web/app/src/voiceMode.ts"] = "docs/architecture/voice-mode.md"
}

// voiceModeFiles are the voice mode path: the machine, the screen's part,
// and what asks whether a chat is held (fixed rule 3), which dictation uses too.
var voiceModeFiles = []string{"voiceMode.ts", "VoiceControls.tsx", "heldSpeech.ts"}

// checkVoiceMode runs the voice mode machine's tests with Node's own test
// runner when Node is on this computer (decision 0501), and always reads
// the source: the voice mode path names no way to send a message, to reach
// the network or to answer an approval card; the machine imports nothing,
// so it reaches only what it is given; the composer gives voice mode its
// own send action and still sends in one place; the voice is only ever one
// on the device; and the voice mode settings are in the registry.
func checkVoiceMode(root string) error {
	problems := voiceModeSourceProblems(root)
	if p := voiceModeSettingsProblems(); len(p) > 0 {
		problems = append(problems, p...)
	}
	if p := voiceModeTestProblems(root); len(p) > 0 {
		problems = append(problems, p...)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return nil
}

// voiceModeForbidden are what the voice mode path must never name: a way to
// send a message or make a chat past the composer, to answer an approval
// card (fixed rule 2: a card is answered by the person, on the card), to
// stop a turn, or to reach the network. Keystone receives no audio, and a
// spoken message is an ordinary one, recorded as any other (fixed rule 4).
var voiceModeForbidden = []string{
	"onSend", "sendMessage", "createChat", "startProjectChat", "createIncognitoChat", "requestSubmit", ".submit(",
	"answerApproval", "approve-always", "approve-task", "stopTurn",
	"fetch(", "sendBeacon", "XMLHttpRequest", "WebSocket", "EventSource", "getUserMedia", "MediaRecorder",
}

func voiceModeSourceProblems(root string) []string {
	var problems []string
	src := filepath.Join(root, "web", "app", "src")
	for _, name := range voiceModeFiles {
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			problems = append(problems, "web/app/src/"+name+", part of voice mode, cannot be read: "+err.Error())
			continue
		}
		for _, bad := range voiceModeForbidden {
			if bytes.Contains(raw, []byte(bad)) {
				problems = append(problems, "web/app/src/"+name+" names "+bad+": voice mode sends only through the composer's own send, answers no card and reaches no network")
			}
		}
	}
	// The machine has no imports, so Node runs it as it is, and so it can
	// reach nothing but what it is given.
	machine, err := os.ReadFile(filepath.Join(src, "voiceMode.ts"))
	if err == nil {
		if regexp.MustCompile(`(?m)^\s*import\s`).Match(machine) {
			problems = append(problems, "web/app/src/voiceMode.ts imports something; the machine is given all it uses")
		}
		// Fixed rule 3, as the machine holds it: no recognizer that is not the
		// device's unless the server has said the chat is not held, and no
		// voice but the device's.
		for _, want := range []string{
			"const sure = clear && !isHeld();",
			"if (!local && !sure) return false; // fixed rule 3",
			"const own = voices.filter((v) => v.local);",
		} {
			if !bytes.Contains(machine, []byte(want)) {
				problems = append(problems, "web/app/src/voiceMode.ts no longer has the line `"+want+"`: fixed rule 3 for speech rests on it (decision 1066)")
			}
		}
	}
	// The screen's part reads only the settings from the API, and speaks
	// only with a voice the browser says is on the device.
	if raw, err := os.ReadFile(filepath.Join(src, "VoiceControls.tsx")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, `from "./api"`) && strings.TrimSpace(line) != `import { listSettings } from "./api";` {
				problems = append(problems, "VoiceControls.tsx takes more than listSettings from api.ts: "+strings.TrimSpace(line))
			}
			if strings.Contains(line, `from "./Approval"`) && strings.TrimSpace(line) != `import { useApprovals } from "./Approval";` {
				problems = append(problems, "VoiceControls.tsx takes more than useApprovals, which only reads, from Approval.tsx: "+strings.TrimSpace(line))
			}
			if strings.Contains(line, `from "./turns"`) && strings.TrimSpace(line) != `import { isActive, useLive } from "./turns";` {
				problems = append(problems, "VoiceControls.tsx takes more than isActive and useLive, which only read, from turns.ts: "+strings.TrimSpace(line))
			}
		}
		if !bytes.Contains(raw, []byte("v.name === how.voice && v.localService")) {
			problems = append(problems, "VoiceControls.tsx no longer speaks only with a voice on the device (v.localService)")
		}
	}
	// Whether a chat is held is the server's word, for both that listen; not told counts as held.
	if raw, err := os.ReadFile(filepath.Join(src, "heldSpeech.ts")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, `from "./api"`) && strings.TrimSpace(line) != `import { chatModel, readProject } from "./api";` {
				problems = append(problems, "heldSpeech.ts takes more than chatModel and readProject, which only read, from api.ts: "+strings.TrimSpace(line))
			}
		}
		for _, want := range []string{"(c) => answer(c.held === true),", "(p) => answer(p.files.some((f) => f.sensitive)),", "() => answer(undefined),"} {
			if !bytes.Contains(raw, []byte(want)) {
				problems = append(problems, "web/app/src/heldSpeech.ts no longer has the line `"+want+"`: fixed rule 3 for speech rests on it (decision 1066)")
			}
		}
	}
	for name, want := range map[string]string{
		"VoiceControls.tsx":     `ask: (answer) => askHeld(place === "new" ? undefined : place, answer),`,
		"DictationControls.tsx": "else d.refuse(is ? words.held : words.unsure);",
	} {
		if raw, err := os.ReadFile(filepath.Join(src, name)); err != nil || !bytes.Contains(raw, []byte(want)) {
			problems = append(problems, "web/app/src/"+name+" no longer asks whether the chat is held, with `"+want+"`: fixed rule 3 for speech rests on it (decision 1066)")
		}
	}
	composer, err := os.ReadFile(filepath.Join(src, "Composer.tsx"))
	if err != nil {
		return append(problems, "web/app/src/Composer.tsx cannot be read: "+err.Error())
	}
	c := string(composer)
	if !strings.Contains(c, "useVoiceMode(area, text, setText, { busy, send: () => send(), quiet: () => void dictation.escape() })") {
		problems = append(problems, "Composer.tsx does not give voice mode only its box, its text, whether it is busy and its own send()")
	}
	if strings.Count(c, "onSend(") != 1 {
		problems = append(problems, "Composer.tsx calls onSend in more than one place; a spoken message goes through send() as a typed one does")
	}
	return problems
}

func voiceModeSettingsProblems() []string {
	reg, err := settings.Registry()
	if err != nil {
		return []string{err.Error()}
	}
	want := map[string]string{
		"voice.mode": "bool", "voice.mode_pause": "duration", "voice.mode_interrupt": "bool", "voice.mode_idle": "duration",
		"voice.mode_on_device": "bool", "voice.speak_voice": "string", "voice.speak_rate": "float", "voice.mode_start_wait": "duration",
	}
	var problems []string
	for key, typ := range want {
		s, ok := settings.Lookup(reg, key)
		if !ok {
			problems = append(problems, key+" is not in the settings registry; the composer draws no voice mode button without it")
			continue
		}
		if s.Type != typ {
			problems = append(problems, fmt.Sprintf("%s is a %s, and the screen reads it as a %s", key, s.Type, typ))
		}
	}
	return problems
}

// voiceModeTestProblems runs web/app/test/voiceMode.test.ts with Node's
// own test runner. Without Node it runs nothing, as the dictation check
// does: Keystone builds with Go alone (decision 0005), and the source
// checks above still hold.
func voiceModeTestProblems(root string) []string {
	node, err := exec.LookPath("node")
	if err != nil {
		return nil
	}
	app := filepath.Join(root, "web", "app")
	ver, err := project.Run(app, node, "--version")
	if err != nil {
		return []string{"node --version failed: " + ver}
	}
	if !nodeReadsTypeScript(ver) {
		return []string{"node " + ver + " cannot run the voice mode tests, which need Node 22.6 or later; update Node"}
	}
	out, err := project.Run(app, node, "--experimental-strip-types", "--test", filepath.Join("test", "voiceMode.test.ts"))
	if err != nil {
		return []string{"the voice mode tests failed (npm test in web/app):\n" + out}
	}
	if !strings.Contains(out, "fail 0") {
		return []string{"the voice mode tests did not report their result:\n" + out}
	}
	return nil
}
