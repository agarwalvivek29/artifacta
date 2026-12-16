package domain

import (
	"strings"
	"testing"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
)

func TestCleanVia(t *testing.T) {
	for in, want := range map[string]string{
		"  claude-code ":            "claude-code",
		"a\nb\x1b[31m":              "ab[31m",
		"evil‮gnp":                  "evilgnp", // right-to-left override
		strings.Repeat("é", 60):     strings.Repeat("é", maxViaRunes),
		"\t\n":                      "",
		"Vivek's agent (laptop) ✻ ": "Vivek's agent (laptop) ✻",
	} {
		if got := CleanVia(in); got != want {
			t.Errorf("CleanVia(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCanResolve(t *testing.T) {
	art := &artifactav1.Artifact{OwnerSub: "owner"}
	root := &artifactav1.Comment{AuthorSub: "author"}
	for sub, want := range map[string]bool{"owner": true, "author": true, "other": false, "": false} {
		if got := CanResolve(art, root, &artifactav1.Identity{Sub: sub}); got != want {
			t.Errorf("CanResolve(%q) = %v, want %v", sub, got, want)
		}
	}
	if CanResolve(art, root, nil) {
		t.Error("nobody signed in must not resolve")
	}
	// An anonymous comment on a LINK artifact has no author; an anonymous caller
	// must not count as its author.
	if CanResolve(art, &artifactav1.Comment{}, &artifactav1.Identity{}) {
		t.Error("empty subjects must not match")
	}
}

func TestEventCursor(t *testing.T) {
	ev := func(epoch string, seq int64) *artifactav1.ThreadEvent {
		return &artifactav1.ThreadEvent{Epoch: epoch, Seq: seq}
	}
	evs := func(epoch string, from, to int64) (out []*artifactav1.ThreadEvent) {
		for i := from; i <= to; i++ {
			out = append(out, ev(epoch, i))
		}
		return out
	}
	cases := []struct {
		name   string
		cur    string
		newest *artifactav1.ThreadEvent
		after  []*artifactav1.ThreadEvent
		want   bool
	}{
		{"no events yet", "0:0", nil, nil, true},
		{"first events after an empty start", "0:0", ev("a", 2), evs("a", 1, 2), true},
		{"start, but the first events are gone", "0:0", ev("a", 1500), evs("a", 501, 1500), false},
		{"up to date", "a:5", ev("a", 5), nil, true},
		{"new events", "a:5", ev("a", 7), evs("a", 6, 7), true},
		{"events after the cursor are gone", "a:5", ev("a", 1500), evs("a", 501, 1500), false},
		{"numbering restarted", "a:5", ev("b", 9), evs("b", 6, 9), false},
		{"restored to an earlier point", "a:9", ev("a", 5), nil, false},
		{"events lost entirely", "a:5", nil, nil, false},
	}
	for _, c := range cases {
		cur, err := ParseEventCursor(c.cur)
		if err != nil {
			t.Fatal(err)
		}
		if got := cur.EventsAfter(c.newest, c.after); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		if cur.String() != c.cur {
			t.Errorf("round trip: %q became %q", c.cur, cur.String())
		}
	}
	for _, bad := range []string{"", "5", "a:", "a:x", ":5", "a:-1"} {
		if _, err := ParseEventCursor(bad); err == nil {
			t.Errorf("ParseEventCursor(%q) should fail", bad)
		}
	}
}
