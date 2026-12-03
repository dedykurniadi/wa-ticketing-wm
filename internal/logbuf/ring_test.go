package logbuf

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"
)

func TestBufferRingOrderAndFilter(t *testing.T) {
	var out bytes.Buffer
	jsonH := slog.NewJSONHandler(&out, nil)
	buf := New(jsonH, 3)
	logger := slog.New(buf)

	logger.Info("satu", "k", 1)
	logger.Warn("dua", "err", errors.New("boom"))
	logger.Error("tiga", "code", 500)
	logger.Info("empat")

	if out.Len() == 0 {
		t.Fatal("expected forwarded JSON output to stdout buffer")
	}

	got := buf.Recent(10, "")
	if len(got) != 3 {
		t.Fatalf("expected 3 entries in capacity-3 ring, got %d", len(got))
	}
	if got[0].Msg != "empat" || got[1].Msg != "tiga" || got[2].Msg != "dua" {
		t.Fatalf("unexpected order: %+v", got)
	}
	if got[2].Attrs["err"] != "boom" {
		t.Fatalf("expected error attr stringified, got %v", got[2].Attrs["err"])
	}

	warns := buf.Recent(10, "warn")
	if len(warns) != 1 || warns[0].Msg != "dua" {
		t.Fatalf("expected 1 WARN entry 'dua', got %+v", warns)
	}

	limited := buf.Recent(1, "")
	if len(limited) != 1 || limited[0].Msg != "empat" {
		t.Fatalf("expected 1 limited entry 'empat', got %+v", limited)
	}
}

func TestBufferWithAttrsAndGroup(t *testing.T) {
	buf := New(nil, 5)
	logger := slog.New(buf).With("svc", "wm").WithGroup("wa")
	logger.Info("connected", "jid", "628111@s.whatsapp.net")

	got := buf.Recent(5, "")
	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(got))
	}
	if got[0].Attrs["svc"] != "wm" {
		t.Fatalf("expected svc=wm, got %+v", got[0].Attrs)
	}
	if got[0].Attrs["wa.jid"] != "628111@s.whatsapp.net" {
		t.Fatalf("expected wa.jid, got %+v", got[0].Attrs)
	}
}
