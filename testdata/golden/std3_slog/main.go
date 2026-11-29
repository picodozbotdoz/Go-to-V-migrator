package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// handler mirrors zerolog's SlogHandler: it renders records itself.
type handler struct {
	out    *strings.Builder
	prefix string
	attrs  []slog.Attr
	min    slog.Level
}

func (h *handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.min }

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	fmt.Fprintf(h.out, "%s %q", r.Level, r.Message)
	for _, a := range h.attrs {
		h.write(a, h.prefix)
	}
	r.Attrs(func(a slog.Attr) bool {
		h.write(a, h.prefix)
		return true
	})
	h.out.WriteString("\n")
	return nil
}

func (h *handler) write(a slog.Attr, prefix string) {
	a.Value = a.Value.Resolve()
	if a.Value.Kind() == slog.KindGroup {
		for _, g := range a.Value.Group() {
			h.write(g, prefix+a.Key+".")
		}
		return
	}
	v := a.Value
	switch v.Kind() {
	case slog.KindString:
		fmt.Fprintf(h.out, " %s%s=%q", prefix, a.Key, v.String())
	case slog.KindInt64:
		fmt.Fprintf(h.out, " %s%s=%d", prefix, a.Key, v.Int64())
	case slog.KindUint64:
		fmt.Fprintf(h.out, " %s%s=%du", prefix, a.Key, v.Uint64())
	case slog.KindFloat64:
		fmt.Fprintf(h.out, " %s%s=%g", prefix, a.Key, v.Float64())
	case slog.KindBool:
		fmt.Fprintf(h.out, " %s%s=%t", prefix, a.Key, v.Bool())
	case slog.KindDuration:
		fmt.Fprintf(h.out, " %s%s=%s", prefix, a.Key, v.Duration())
	case slog.KindTime:
		fmt.Fprintf(h.out, " %s%s=%d", prefix, a.Key, v.Time().Year())
	default:
		switch x := v.Any().(type) {
		case error:
			fmt.Fprintf(h.out, " %s%s=err(%s)", prefix, a.Key, x.Error())
		default:
			fmt.Fprintf(h.out, " %s%s=%v", prefix, a.Key, v.String())
		}
	}
}

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	h2 := *h
	h2.attrs = append(append([]slog.Attr{}, h.attrs...), as...)
	return &h2
}

func (h *handler) WithGroup(name string) slog.Handler {
	h2 := *h
	h2.prefix = h.prefix + name + "."
	return &h2
}

// V cannot tell a named basic type from its base inside an interface
// value, so LogValuers and durations passed as `any` use distinct shapes.
type secret struct{ pw string }

func (s secret) LogValue() slog.Value { return slog.StringValue("***") }

func main() {
	var sb strings.Builder
	h := &handler{out: &sb, min: slog.LevelInfo}
	l := slog.New(h)
	l.Info("hello", "user", "ann", "n", 3, slog.Bool("ok", true))
	l.Debug("hidden", "x", 1)
	l.Warn("careful", slog.Duration("dur", 1500*time.Millisecond), "ratio", 0.25, "u", uint64(7))
	l.Error("failed", "error", errors.New("boom"), "pw", secret{"hunter2"})
	l.With("req", 42).WithGroup("http").Info("served", slog.Group("resp", slog.Int("code", 200), slog.String("ct", "json")))
	l.Log(context.Background(), slog.LevelWarn+1, "custom", "t", time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC))
	l.Info("odd", "dangling")
	fmt.Print(sb.String())

	fmt.Println(slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError, slog.LevelError+2, slog.LevelDebug-1)
	a := slog.Any("k", 12)
	fmt.Println(a.Key, a.Value.Kind(), a.Value.Int64(), a.Value.Kind() == slog.KindInt64)
	fmt.Println(slog.String("s", "v").Value.String(), slog.Float64("f", 1.5).Value.Float64())
	fmt.Println(h.Enabled(context.Background(), slog.LevelDebug), l.Enabled(context.Background(), slog.LevelError))
}
