package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	artifactav1 "github.com/agarwalvivek29/here.now/packages/schema/generated/go/artifacta/v1"
)

// ErrBusy means another writer held an artifact for too long. Try again later.
var ErrBusy = errors.New("artifact is busy")

// ErrNoChange is returned by an UpdateThread callback when the thread is already
// in the wanted state: nothing is written and no event is recorded.
var ErrNoChange = errors.New("no change")

const maxViaRunes = 40

// CleanVia normalises the self-declared tool label on a comment ("claude-code").
// It is shown to other people, so control and formatting characters are dropped.
func CleanVia(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if !unicode.IsPrint(r) {
			continue
		}
		if n == maxViaRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// CanResolve reports whether who may resolve or reopen the thread started by
// root: the artifact's owner, or the person who started it. The caller must
// already have checked CanView.
func CanResolve(art *artifactav1.Artifact, root *artifactav1.Comment, who *artifactav1.Identity) bool {
	sub := who.GetSub()
	return sub != "" && (sub == art.GetOwnerSub() || sub == root.GetAuthorSub())
}

// EventCursor is a position in one artifact's thread events. Clients treat its
// string form as opaque.
type EventCursor struct {
	Epoch string
	Seq   int64
}

// noEventsEpoch marks the position before an artifact's first event.
const noEventsEpoch = "0"

func (c EventCursor) String() string {
	if c.Seq == 0 {
		return noEventsEpoch + ":0"
	}
	return c.Epoch + ":" + strconv.FormatInt(c.Seq, 10)
}

// ParseEventCursor reads the form String writes.
func ParseEventCursor(s string) (EventCursor, error) {
	epoch, num, ok := strings.Cut(s, ":")
	seq, err := strconv.ParseInt(num, 10, 64)
	if !ok || epoch == "" || err != nil || seq < 0 {
		return EventCursor{}, fmt.Errorf("invalid cursor %q", s)
	}
	return EventCursor{Epoch: epoch, Seq: seq}, nil
}

// EventsAfter decides whether c can be continued, given the newest event stored
// (nil = none) and the stored events with seq > c.Seq, in order. It returns false
// when events may have been missed: the numbering restarted, or the events right
// after c are no longer kept.
func (c EventCursor) EventsAfter(newest *artifactav1.ThreadEvent, after []*artifactav1.ThreadEvent) bool {
	start := c.Seq == 0
	switch {
	case newest == nil:
		return start
	case !start && newest.GetEpoch() != c.Epoch, c.Seq > newest.GetSeq():
		return false
	case len(after) == 0:
		return c.Seq == newest.GetSeq()
	default:
		return after[0].GetSeq() == c.Seq+1
	}
}
