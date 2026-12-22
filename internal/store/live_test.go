package store

import (
	"encoding/json"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestLiveStepsOfAnAIAreReadNewestFirst(t *testing.T) {
	s := openDB(t, ":memory:")
	put := func(group string, want bool, more string, step proto.LiveStep) {
		t.Helper()
		check(t, s.Write(func(tx *Tx) error {
			added, err := tx.PutLive(group, step, more)
			equal(t, added, want)
			return err
		}))
	}
	// The more of a step is any text: SQLite takes it into the JSON as it is.
	const more = "\x00a \"b\" \\ <c> & \n\u2028 é"
	put("g", true, "", proto.LiveStep{N: 1, AI: "ai", Kind: "say", Text: "a < b"})
	put("g", true, more, proto.LiveStep{N: 2, AI: "ai", Task: "t1", Kind: "doc", Text: "a.md", Has: true})
	put("g", true, "", proto.LiveStep{N: 3, AI: "ai", Task: "t1", Kind: "say", Text: "third"})
	put("g", true, "", proto.LiveStep{N: 4, AI: "ai", Task: "t2", Kind: "doc", Text: "b.md"})
	put("g", true, "", proto.LiveStep{N: 4, AI: "other", Kind: "say"})
	put("h", true, "", proto.LiveStep{N: 4, AI: "ai", Kind: "say"})
	put("g", false, "other", proto.LiveStep{N: 1, AI: "ai", Task: "t1", Kind: "end", Text: "a repeat"})

	v := snapshot(t, s, "g")
	const (
		first  = `{"n":1,"ai":"ai","k":"say","text":"a < b"}`
		second = `{"n":2,"ai":"ai","task":"t1","k":"doc","text":"a.md","has":true}`
		third  = `{"n":3,"ai":"ai","task":"t1","k":"say","text":"third"}`
		fourth = `{"n":4,"ai":"ai","task":"t2","k":"doc","text":"b.md"}`
	)
	for _, c := range []struct {
		task, kind string
		before     int64
		limit      int
		want       []string
	}{
		{"", "", 0, 9, []string{fourth, third, second, first}},
		{"", "", 0, 2, []string{fourth, third}},
		{"", "", 3, 9, []string{second, first}},
		{"t1", "", 0, 9, []string{third, second}},
		{"", "doc", 0, 9, []string{fourth, second}},
		{"t1", "doc", 0, 9, []string{second}},
	} {
		page, err := v.PageLive("ai", c.task, c.kind, c.before, c.limit)
		check(t, err)
		liveTexts(t, page, c.want...)
	}

	one, err := v.LiveStep("ai", 2)
	check(t, err)
	var step proto.LiveStep
	check(t, json.Unmarshal(one[0], &step))
	equal(t, step, proto.LiveStep{N: 2, AI: "ai", Task: "t1", Kind: "doc", Text: "a.md", More: more})
	one, err = v.LiveStep("ai", 1)
	check(t, err)
	liveTexts(t, one, first)
	one, err = v.LiveStep("ai", 9)
	check(t, err)
	liveTexts(t, one)
}

func liveTexts(t *testing.T, page []json.RawMessage, want ...string) {
	t.Helper()
	got := []string{}
	for _, raw := range page {
		got = append(got, string(raw))
	}
	equal(t, got, append([]string{}, want...))
}

func TestPutLiveFailure(t *testing.T) {
	s := openDB(t, ":memory:")
	_, err := s.db.Exec("DROP TABLE live")
	check(t, err)
	transferError(t, s.Write(func(tx *Tx) error {
		_, err := tx.PutLive("g", proto.LiveStep{N: 1, AI: "ai", Kind: "say"}, "")
		return err
	}), "no such table: live")
}
