// Package logs is the app's log: a zap logger that every package writes to,
// on the standard error, kept in memory for the window's log page and, once
// Init gave one, written to a file.
package logs

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const (
	// keep is how many entries the window can look back at.
	keep = 500
	// maxFile is the size at which the log file starts over.
	maxFile = 2 << 20
)

// Entry is one line of the log, as the window shows it.
type Entry struct {
	Time  time.Time
	Level zapcore.Level
	// Name is the part of the app that wrote it: "app", "launcher", "vr".
	Name string
	// Text is the message followed by its fields.
	Text string
}

// buffer keeps the last entries.
type buffer struct {
	mu      sync.Mutex
	entries []Entry
	subs    []func()
	enc     zapcore.Encoder
}

var mem = &buffer{enc: zapcore.NewConsoleEncoder(zapcore.EncoderConfig{
	// The fields alone: the entry's own parts are kept apart.
	ConsoleSeparator: " ",
	EncodeDuration:   zapcore.StringDurationEncoder,
	EncodeTime:       zapcore.ISO8601TimeEncoder,
})}

// memCore is the view of the buffer a logger holds, with its fields: a
// zapcore.Core, so the logger writes to the buffer as it writes to the file.
type memCore struct {
	buf    *buffer
	fields []zapcore.Field
}

func (c memCore) Enabled(l zapcore.Level) bool { return l >= zapcore.InfoLevel }

func (c memCore) With(fields []zapcore.Field) zapcore.Core {
	return memCore{buf: c.buf, fields: append(append([]zapcore.Field(nil), c.fields...), fields...)}
}

func (c memCore) Check(e zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(e.Level) {
		return ce.AddCore(e, c)
	}
	return ce
}

func (c memCore) Write(e zapcore.Entry, fields []zapcore.Field) error {
	text := e.Message
	if all := append(append([]zapcore.Field(nil), c.fields...), fields...); len(all) > 0 {
		// The encoder writes the fields as JSON after an empty message.
		if b, err := c.buf.enc.EncodeEntry(zapcore.Entry{}, all); err == nil {
			if s := strings.TrimSpace(b.String()); s != "" {
				text += "  " + s
			}
			b.Free()
		}
	}
	c.buf.add(Entry{Time: e.Time, Level: e.Level, Name: e.LoggerName, Text: text})
	return nil
}

func (c memCore) Sync() error { return nil }

func (b *buffer) add(e Entry) {
	b.mu.Lock()
	b.entries = append(b.entries, e)
	if len(b.entries) > keep {
		b.entries = append(b.entries[:0], b.entries[len(b.entries)-keep:]...)
	}
	subs := b.subs
	b.mu.Unlock()
	for _, f := range subs {
		f()
	}
}

// Entries returns the last n entries, oldest first.
func Entries(n int) []Entry {
	mem.mu.Lock()
	defer mem.mu.Unlock()
	from := max(len(mem.entries)-n, 0)
	return append([]Entry(nil), mem.entries[from:]...)
}

// Clear empties what the window looks back at. The file keeps everything.
func Clear() {
	mem.mu.Lock()
	mem.entries = nil
	subs := mem.subs
	mem.mu.Unlock()
	for _, f := range subs {
		f()
	}
}

// Subscribe has fn called after every entry, from the goroutine that wrote
// it. fn must not block, and must not log.
func Subscribe(fn func()) {
	mem.mu.Lock()
	defer mem.mu.Unlock()
	mem.subs = append(mem.subs[:len(mem.subs):len(mem.subs)], fn)
}

var (
	logger atomic.Pointer[zap.Logger]
	file   *os.File
)

func encoder() zapcore.Encoder {
	cfg := zap.NewProductionEncoderConfig()
	cfg.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05.000")
	cfg.EncodeLevel = zapcore.CapitalLevelEncoder
	cfg.EncodeDuration = zapcore.StringDurationEncoder
	cfg.ConsoleSeparator = "  "
	return zapcore.NewConsoleEncoder(cfg)
}

// console writes to the standard error and to the window's buffer.
func console() zapcore.Core {
	return zapcore.NewTee(zapcore.NewCore(encoder(), zapcore.Lock(os.Stderr), zapcore.InfoLevel), memCore{buf: mem})
}

func init() {
	logger.Store(zap.New(console()))
}

// Init has the log written to the file at path as well, which starts over
// once it has grown large. Without it, the log goes to the standard error
// alone.
func Init(path string) error {
	if info, err := os.Stat(path); err == nil && info.Size() > maxFile {
		_ = os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	file = f
	disk := zapcore.NewCore(encoder(), zapcore.AddSync(f), zapcore.DebugLevel)
	logger.Store(zap.New(zapcore.NewTee(console(), disk), zap.AddStacktrace(zapcore.PanicLevel)))
	return nil
}

// Close writes out what is left and closes the file.
func Close() {
	_ = logger.Load().Sync()
	if file != nil {
		logger.Store(zap.New(console()))
		_ = file.Close()
		file = nil
	}
}

// L returns the app's logger.
func L() *zap.Logger { return logger.Load() }

// Named returns the logger of one part of the app.
func Named(name string) *zap.Logger { return logger.Load().Named(name) }
