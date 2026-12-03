package logbuf

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// Entry merepresentasikan satu baris log yang disimpan di ring buffer.
type Entry struct {
	Time  time.Time      `json:"time"`
	Level string         `json:"level"`
	Msg   string         `json:"msg"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

type ringStore struct {
	mu       sync.RWMutex
	entries  []Entry
	capacity int
	head     int
	count    int
}

// Buffer adalah slog.Handler yang meneruskan log ke handler berikutnya
// sekaligus menyimpan N entri log terbaru di memori.
type Buffer struct {
	next   slog.Handler
	store  *ringStore
	attrs  []slog.Attr
	groups []string
}

// New membuat Buffer baru dengan kapasitas ring buffer tertentu.
// Jika capacity <= 0, default-nya 300 entri.
func New(next slog.Handler, capacity int) *Buffer {
	if capacity <= 0 {
		capacity = 300
	}
	return &Buffer{
		next: next,
		store: &ringStore{
			entries:  make([]Entry, capacity),
			capacity: capacity,
		},
	}
}

func (b *Buffer) Enabled(ctx context.Context, level slog.Level) bool {
	if b.next == nil {
		return true
	}
	return b.next.Enabled(ctx, level)
}

func (b *Buffer) Handle(ctx context.Context, r slog.Record) error {
	attrs := make(map[string]any)
	prefix := ""
	if len(b.groups) > 0 {
		prefix = strings.Join(b.groups, ".") + "."
	}

	collect := func(p string, a slog.Attr) {
		a.Value = a.Value.Resolve()
		if a.Equal(slog.Attr{}) {
			return
		}
		if a.Value.Kind() == slog.KindGroup {
			subPrefix := p
			if a.Key != "" {
				subPrefix += a.Key + "."
			}
			for _, ga := range a.Value.Group() {
				ga.Value = ga.Value.Resolve()
				if ga.Key != "" {
					attrs[subPrefix+ga.Key] = attrValue(ga.Value)
				}
			}
			return
		}
		if a.Key != "" {
			attrs[p+a.Key] = attrValue(a.Value)
		}
	}

	for _, a := range b.attrs {
		collect("", a)
	}
	r.Attrs(func(a slog.Attr) bool {
		collect(prefix, a)
		return true
	})

	if len(attrs) == 0 {
		attrs = nil
	}

	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}

	b.store.push(Entry{
		Time:  t.UTC(),
		Level: r.Level.String(),
		Msg:   r.Message,
		Attrs: attrs,
	})

	if b.next != nil {
		return b.next.Handle(ctx, r)
	}
	return nil
}

func (b *Buffer) WithAttrs(attrs []slog.Attr) slog.Handler {
	var next slog.Handler
	if b.next != nil {
		next = b.next.WithAttrs(attrs)
	}
	prefix := ""
	if len(b.groups) > 0 {
		prefix = strings.Join(b.groups, ".") + "."
	}
	combined := slices.Clone(b.attrs)
	for _, a := range attrs {
		if prefix != "" && a.Key != "" {
			a.Key = prefix + a.Key
		}
		combined = append(combined, a)
	}
	return &Buffer{
		next:   next,
		store:  b.store,
		attrs:  combined,
		groups: slices.Clone(b.groups),
	}
}

func (b *Buffer) WithGroup(name string) slog.Handler {
	if name == "" {
		return b
	}
	var next slog.Handler
	if b.next != nil {
		next = b.next.WithGroup(name)
	}
	groups := append(slices.Clone(b.groups), name)
	return &Buffer{
		next:   next,
		store:  b.store,
		attrs:  slices.Clone(b.attrs),
		groups: groups,
	}
}

// Recent mengembalikan entri log terbaru (urutan terbaru di awal),
// opsional difilter menurut level (mis. "INFO", "WARN", "ERROR").
func (b *Buffer) Recent(limit int, level string) []Entry {
	if b == nil || b.store == nil {
		return nil
	}
	return b.store.recent(limit, level)
}

func (s *ringStore) push(e Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[s.head] = e
	s.head = (s.head + 1) % s.capacity
	if s.count < s.capacity {
		s.count++
	}
}

func (s *ringStore) recent(limit int, level string) []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.count == 0 {
		return []Entry{}
	}
	if limit <= 0 || limit > s.count {
		limit = s.count
	}
	level = strings.ToUpper(strings.TrimSpace(level))

	out := make([]Entry, 0, limit)
	for i := 0; i < s.count && len(out) < limit; i++ {
		idx := (s.head - 1 - i + s.capacity) % s.capacity
		e := s.entries[idx]
		if level != "" && !strings.EqualFold(e.Level, level) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func attrValue(v slog.Value) any {
	switch v.Kind() {
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return err.Error()
		}
		return v.Any()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().UTC().Format(time.RFC3339)
	default:
		return v.Any()
	}
}
