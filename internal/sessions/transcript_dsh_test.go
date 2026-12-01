package sessions

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A dsh session's conversation, in the order of its file: the prompts the
// user typed (a /<skill> included), the model's words, reasoning and calls
// of tools, and what each tool answered. What dsh puts in itself (the
// runtime context, the instructions, the skill catalog, a time note) is
// left out.
func TestTranscriptDsh(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session.v4.jsonl")
	writeLines(t, file,
		`{"type":"session","version":4,"id":"s1","cwd":"/w","isSeeded":false,"delegationDepth":0}`,
		`{"type":"user/message","seq":1,"time":1790503201000,"data":{"content":[{"type":"text","text":"Fix the login bug"}],"source":{"kind":"user"},"role":"user"}}`,
		`{"type":"user/message","seq":2,"time":1790503201001,"data":{"content":[{"type":"text","text":"<system-reminder>left out"}],"source":{"kind":"runtime-context"},"role":"user"}}`,
		`{"type":"assistant/message","seq":3,"time":1790503260000,"data":{"message":{"role":"assistant","content":[{"type":"reasoning","text":"The user wants the login fixed."},{"type":"text","text":"I'll read the file first."},{"type":"tool-call","id":"c1","name":"read","arguments":"{\"p\":1}"}],"source":{"kind":"model"}}}}`,
		`{"type":"tool/result","seq":4,"time":1790503261000,"data":{"message":{"role":"tool","content":[{"type":"text","text":"package login"},{"type":"text","text":"line two"}]},"toolCallId":"c1"}}`,
		`{"type":"assistant/message","seq":5,"time":1790503270000,"data":{"message":{"role":"assistant","content":[{"type":"text","text":"Fixed: the check was inverted."}],"source":{"kind":"model"}}}}`,
		`{"type":"user/message","seq":6,"time":1790503271000,"data":{"content":[{"type":"text","text":"skill text"}],"source":{"kind":"skill-invocation","name":"coding-rules"},"role":"user"}}`,
		`{"type":"user/message","seq":7,"time":1790503272000,"data":{"content":[{"type":"text","text":"Thanks"}],"source":{"kind":"user"},"role":"user"}}`,
	)
	tr, err := TranscriptOf(Session{Agent: "dsh", ID: "s1", Path: file})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"user/text: Fix the login bug",
		"assistant/thinking: The user wants the login",
		"assistant/text: I'll read the file first",
		`assistant/tool_use/read: { "p": 1 }`,
		"tool/tool_result: package login line two",
		"assistant/text: Fixed: the check was inv",
		"user/text: /coding-rules",
		"user/text: Thanks",
	}
	if got := kinds(tr.Parts); !reflect.DeepEqual(got, want) {
		t.Fatalf("parts\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A packed dsh session reads as an unpacked one does.
func TestTranscriptDshPacked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session.v4.jsonl.zstd")
	writeFile(t, file, string(dshFrames(t,
		`{"type":"session","version":4,"id":"s1","cwd":"/w","isSeeded":false,"delegationDepth":0}`,
		`{"type":"user/message","seq":1,"time":1790503201000,"data":{"content":[{"type":"text","text":"Fix the login bug"}],"source":{"kind":"user"},"role":"user"}}`,
		`{"type":"assistant/message","seq":2,"time":1790503260000,"data":{"message":{"role":"assistant","content":[{"type":"text","text":"Done."}],"source":{"kind":"model"}}}}`,
	)))
	tr, err := TranscriptOf(Session{Agent: "dsh", ID: "s1", Path: file})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"user/text: Fix the login bug", "assistant/text: Done."}
	if got := kinds(tr.Parts); !reflect.DeepEqual(got, want) {
		t.Fatalf("parts\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A seeded session's transcript is its own part: what it inherited from the
// session it was forked from is not said again.
func TestTranscriptDshSeed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session.v4.jsonl")
	writeLines(t, file,
		`{"type":"session","version":4,"id":"s2","cwd":"/w","isSeeded":true,"delegationDepth":0}`,
		`{"type":"user/message","seq":1,"time":1790503201000,"data":{"content":[{"type":"text","text":"old question"}],"source":{"kind":"user"},"role":"user"}}`,
		`{"type":"assistant/message","seq":2,"time":1790503202000,"data":{"message":{"role":"assistant","content":[{"type":"text","text":"old answer"}],"source":{"kind":"model"}}}}`,
		`{"type":"session/end-seed","seq":3,"time":1790503203000,"data":{"inherited":true}}`,
		`{"type":"user/message","seq":4,"time":1790503204000,"data":{"content":[{"type":"text","text":"new question"}],"source":{"kind":"user"},"role":"user"}}`,
		`{"type":"assistant/message","seq":5,"time":1790503205000,"data":{"message":{"role":"assistant","content":[{"type":"text","text":"new answer"}],"source":{"kind":"model"}}}}`,
	)
	tr, err := TranscriptOf(Session{Agent: "dsh", ID: "s2", Path: file})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"user/text: new question", "assistant/text: new answer"}
	if got := kinds(tr.Parts); !reflect.DeepEqual(got, want) {
		t.Fatalf("parts\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// What isn't a dsh session says so, rather than reading as an empty one.
func TestTranscriptDshNotASession(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session.v4.jsonl")
	writeLines(t, file, `{"type":"event","seq":1}`)
	if _, err := TranscriptOf(Session{Agent: "dsh", ID: "x", Path: file}); err == nil {
		t.Fatal("no error for a file that isn't a dsh session")
	}
}
