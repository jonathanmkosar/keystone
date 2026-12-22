package operations

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"
)

// The whole list of a person's tasks, a page at a time: newest first, each
// task once, a task started between two pages moving nothing, another
// person's never, and no next on the last page.
func TestEveryTaskAPageAtATime(t *testing.T) {
	ctx := context.Background()
	in := newInstall(t)
	s := newStore(t, in, "Operations Person Pages")
	other := newStore(t, in, "Operations Person Pages Two")
	from := newChat(t, s, "Harbour plans")
	add := func(n int) {
		id := fmt.Sprintf("task-%02d", n)
		at := now.Add(time.Duration(n-100) * time.Minute).UTC().Format(stampLayout)
		addTask(t, s, taskRow{id: id, chat: from, work: newChat(t, s, id), title: id, status: "done", requestID: "req-" + id, budget: "0", created: at, ended: at})
	}
	for n := 1; n <= 7; n++ {
		add(n)
	}
	var got []string
	var before int64
	pages := 0
	for {
		page, err := TasksBefore(ctx, s, before, 3)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, l := range page.Tasks {
			got = append(got, l.ID)
		}
		if pages == 1 {
			if page.Counts["done"] != 7 {
				t.Errorf("counts: %v", page.Counts)
			}
			add(8) // started while the person reads on
		}
		if page.Next == "" {
			break
		}
		if before, err = strconv.ParseInt(page.Next, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	want := "[task-07 task-06 task-05 task-04 task-03 task-02 task-01]"
	if fmt.Sprint(got) != want || pages != 3 {
		t.Errorf("%d pages held %v, want 3 with %s", pages, got, want)
	}
	page, err := TasksBefore(ctx, other, 0, 3)
	if err != nil || len(page.Tasks) != 0 || page.Next != "" {
		t.Errorf("another person's page: %+v, %v", page, err)
	}
}
