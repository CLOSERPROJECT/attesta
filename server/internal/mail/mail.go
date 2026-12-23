package mail

import (
	"context"
	"strings"
	"sync"
)

type Mailer interface {
	// A caller that has already stored the change it reports should log the
	// error and carry on, not undo the change.
	Send(ctx context.Context, msg Message) error
	// AbsoluteURL turns a path into a link for a message body. Without a public
	// base URL the result is the path alone, with a leading slash.
	AbsoluteURL(path string) string
}

type Message struct {
	// Kind names the event for callers and tests; it is not sent.
	Kind    string
	To      []string
	Subject string
	Body    string
}

// Discard drops every message and has no public base URL.
var Discard Mailer = discard{}

type discard struct {
	baseURL string
}

func (discard) Send(context.Context, Message) error { return nil }

func (d discard) AbsoluteURL(path string) string { return absoluteURL(d.baseURL, path) }

// Recorder keeps what it is asked to send, for tests. Its zero value is ready.
type Recorder struct {
	BaseURL string
	// Err is what Send returns; the message is kept either way.
	Err error

	mu       sync.Mutex
	messages []Message
}

func (r *Recorder) Send(_ context.Context, msg Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages = append(r.messages, clone(msg))
	return r.Err
}

func (r *Recorder) AbsoluteURL(path string) string { return absoluteURL(r.BaseURL, path) }

func (r *Recorder) Messages() []Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Message, len(r.messages))
	for i, msg := range r.messages {
		out[i] = clone(msg)
	}
	return out
}

func clone(msg Message) Message {
	msg.To = append([]string(nil), msg.To...)
	return msg
}

func absoluteURL(base, path string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	path = strings.TrimSpace(path)
	if path == "" {
		return base
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}
