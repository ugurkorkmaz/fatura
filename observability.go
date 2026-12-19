package fatura

import "time"

// LogEntry describes one observable client event. Loggers must not receive
// credentials, session tokens, request bodies, or document payloads; the
// client logs only safe metadata and redacted errors.
type LogEntry struct {
	Level      string
	Event      string
	Op         string
	Command    string
	PageName   string
	CallID     string
	Method     string
	Path       string
	Attempt    int
	StatusCode int
	Duration   time.Duration
	Error      string
}

// Logger receives client events. Implementations must be safe for concurrent
// calls. The default logger is nil (logging disabled).
type Logger interface {
	Log(entry LogEntry)
}

// LoggerFunc adapts a function to the Logger interface.
type LoggerFunc func(LogEntry)

// Log implements Logger.
func (f LoggerFunc) Log(entry LogEntry) {
	if f != nil {
		f(entry)
	}
}

func (c *Client) log(entry LogEntry) {
	if c.logger != nil {
		c.logger.Log(entry)
	}
}
