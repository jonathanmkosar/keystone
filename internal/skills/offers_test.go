package skills

import (
	"testing"
	"time"
)

func TestRequestsThatMayBeOneJob(t *testing.T) {
	at := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	ask := func(turn, chat, said string, ago time.Duration, tools ...string) Asked {
		return Asked{TurnID: turn, ChatID: chat, Said: said, At: at.Add(-ago), Tools: tools}
	}
	newest := ask("1", "a", "Please write the harbour notice for Tuesday, high tide first.", 0, "tides")
	for _, x := range []struct {
		name string
		b    Asked
		want bool
	}{
		{"the same job for another day", ask("2", "b", "Write a harbour notice for the 14th", 200*time.Hour), true},
		{"other words, and the same tools", ask("3", "b", "Can you do the notice?", 200*time.Hour, "tides"), true},
		{"another job", ask("4", "b", "What is a good soup for a cold day?", 200*time.Hour), false},
		{"going on in the same chat", ask("5", "a", "Write the harbour notice for Tuesday", time.Hour), false},
		{"the next week in the same chat", ask("6", "a", "Write the harbour notice for Tuesday", 170*time.Hour), true},
		{"itself", newest, false},
	} {
		if got := Alike(newest, x.b); got != x.want {
			t.Errorf("%s: %v, want %v", x.name, got, x.want)
		}
	}
	if IsJob(ask("7", "a", "Thanks!", 0)) || IsJob(ask("8", "a", "And tides?", 0)) || !IsJob(newest) || !IsJob(ask("9", "a", "tides", 0, "tides")) {
		t.Error("what is a job is told wrongly")
	}
}

func TestAnOffersAnswerIsRead(t *testing.T) {
	asked := []Asked{{TurnID: "1"}, {TurnID: "2"}, {TurnID: "3"}}
	d, same, err := ReadOffer("```json\n{\"same\":[3, 9],\"name\":\"Harbour notice\",\"when\":\"w\",\"instructions\":\"i\"}\n```", asked, 2)
	if err != nil || d.Name != "Harbour notice" || len(same) != 2 || same[0].TurnID != "1" || same[1].TurnID != "3" {
		t.Errorf("it was read as %+v, %+v, %v", d, same, err)
	}
	for _, none := range []string{`{"same":[]}`, `{"same":[1],"name":"x"}`, `{"same":[9],"name":"x"}`} {
		if _, same, err := ReadOffer(none, asked, 2); err != nil || same != nil {
			t.Errorf("%s gave %+v, %v", none, same, err)
		}
	}
	if _, _, err := ReadOffer("They are the same.", asked, 2); err == nil {
		t.Error("an answer with no JSON was read")
	}
}
