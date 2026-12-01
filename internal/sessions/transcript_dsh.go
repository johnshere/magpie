package sessions

// DeepSeek Harness (dsh) writes a session as a header line and one event a
// line, in session.v<N>.jsonl[.zstd] (dsh.go): a prompt is a user/message
// whose source is the user's, the model's words, reasoning and calls are an
// assistant/message's content, and a tool's answer is a tool/result. The
// instructions and runtime context dsh sends around a prompt are its own
// (source kinds agent-instructions, runtime-context, skill-catalog and
// time-context), not the user's: they are left out. A forked session starts
// with the events it inherited, which are not said again here: those up to
// the last session/end-seed marked inherited (format 2 and later), or the
// first seedLength events (format 1).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// dshBlock is one content block of a dsh message: words, the model's
// reasoning, a call of a tool, or an image.
type dshBlock struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // a tool-call's, a JSON string
}

// dshTEvent is the part of an event line the transcript reads.
type dshTEvent struct {
	Type string `json:"type"`
	Data struct {
		Source struct {
			Kind string `json:"kind"`
			Name string `json:"name"` // a skill-invocation's skill
		} `json:"source"`
		Content []dshBlock `json:"content"`
		Message struct {
			Content []dshBlock `json:"content"`
		} `json:"message"`
	} `json:"data"`
}

// dshTranscript reads a dsh session's conversation: what the user typed, the
// model's words and reasoning, each tool it called and what the tool
// answered. The file is only read.
func dshTranscript(path string, add func(bool, Part) bool) error {
	head, err := dshTranscriptHead(path)
	if err != nil {
		return err
	}
	cut, err := dshInherited(path, head)
	if err != nil {
		return err
	}
	var n int64
	first, more := true, true
	_, err = scanAt(path, 0, nil, func(b []byte, _, _ int64) bool {
		if first {
			first = false
			return true
		}
		i := n
		n++
		if i < cut {
			return true
		}
		var e dshTEvent
		if json.Unmarshal(b, &e) != nil {
			return true
		}
		switch e.Type {
		case "user/message":
			more = dshTranscriptUser(e, add)
		case "assistant/message":
			for _, p := range dshTranscriptParts(e.Data.Message.Content) {
				more = add(false, p) && more
			}
		case "tool/result":
			blocks := e.Data.Message.Content
			if len(blocks) == 0 {
				blocks = e.Data.Content
			}
			if t := dshTranscriptResult(blocks); t != "" {
				more = add(true, Part{Role: "tool", Kind: "tool_result", Text: t}) && more
			}
		}
		return more
	})
	return err
}

// dshTranscriptHead reads a session file's header line.
func dshTranscriptHead(path string) (dshHead, error) {
	var h dshHead
	f, err := openLines(path)
	if err != nil {
		return h, err
	}
	defer f.Close()
	b, err := bufio.NewReaderSize(f, 64<<10).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return h, err
	}
	if json.Unmarshal(bytes.TrimSpace(b), &h) != nil || h.Type != "session" || h.ID == "" {
		return h, fmt.Errorf("%s: not a dsh session", path)
	}
	return h, nil
}

// dshInherited is how many events of a seeded session came from the session
// it was forked from: a forked session holds them before its own.
func dshInherited(path string, h dshHead) (int64, error) {
	if !h.IsSeeded {
		return 0, nil
	}
	if h.Version < 2 {
		return h.SeedLength, nil
	}
	cut, n, first := int64(-1), int64(0), true
	_, err := scanAt(path, 0, nil, func(b []byte, _, _ int64) bool {
		if first {
			first = false
			return true
		}
		var e struct {
			Type string `json:"type"`
			Data struct {
				Inherited bool `json:"inherited"`
			} `json:"data"`
		}
		if json.Unmarshal(b, &e) == nil && e.Type == "session/end-seed" && e.Data.Inherited {
			cut = n + 1
		}
		n++
		return true
	})
	if err != nil {
		return 0, err
	}
	if cut < 0 {
		return 0, nil
	}
	return cut, nil
}

// dshTranscriptUser adds what a user/message says to the conversation, when
// it is the user's: a prompt typed, or a /<skill> typed.
func dshTranscriptUser(e dshTEvent, add func(bool, Part) bool) bool {
	switch e.Data.Source.Kind {
	case "user":
		var text []string
		images := false
		for _, b := range e.Data.Content {
			switch b.Type {
			case "text":
				if b.Text != "" {
					text = append(text, b.Text)
				}
			case "image":
				images = true
			}
		}
		more := true
		if len(text) > 0 {
			more = add(true, Part{Role: "user", Kind: "text", Text: strings.Join(text, "\n")})
		}
		if more && images {
			more = add(true, Part{Role: "user", Kind: "image", Text: "[image]"})
		}
		return more
	case "skill-invocation":
		name := e.Data.Source.Name
		if name == "" {
			return true
		}
		if !strings.HasPrefix(name, "/") {
			name = "/" + name
		}
		return add(true, Part{Role: "user", Kind: "text", Text: name})
	}
	return true
}

// dshTranscriptParts are the parts of an assistant message's content.
func dshTranscriptParts(blocks []dshBlock) []Part {
	var out []Part
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				out = append(out, textPart("assistant", b.Text))
			}
		case "reasoning":
			if b.Text != "" {
				out = append(out, Part{Role: "assistant", Kind: "thinking", Text: b.Text})
			}
		case "tool-call":
			if b.Name != "" {
				out = append(out, Part{Role: "assistant", Kind: "tool_use", Name: b.Name, Text: dshTranscriptArgs(b.Arguments)})
			}
		case "image":
			out = append(out, Part{Role: "assistant", Kind: "image", Text: "[image]"})
		}
	}
	return out
}

// dshTranscriptArgs is a tool-call's arguments as JSON laid out for reading.
func dshTranscriptArgs(args string) string {
	if args == "" {
		return ""
	}
	if !json.Valid([]byte(args)) {
		return args
	}
	return pretty(json.RawMessage(args))
}

// dshTranscriptResult is what a tool answered, its text blocks joined.
func dshTranscriptResult(blocks []dshBlock) string {
	var out []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				out = append(out, b.Text)
			}
		case "image":
			out = append(out, "[image]")
		}
	}
	return strings.Join(out, "\n")
}
