package logx

import (
	"context"
	"io"
	"log/slog"
)

// Handler writes the standard log as JSON lines, each with the ID of the
// request it was logged in, and makes an event of each record at warn and
// above that is logged with a context carrying a recorder.
type Handler struct {
	json  slog.Handler
	attrs []slog.Attr
}

func NewHandler(w io.Writer, level slog.Leveler) *Handler {
	return &Handler{json: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})}
}

func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.json.Enabled(ctx, level)
}

func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	if ctx == nil {
		ctx = context.Background()
	}
	req := RequestFrom(ctx)
	if req != nil {
		record.AddAttrs(slog.String("request_id", req.ID))
	}
	err := h.json.Handle(ctx, record)
	if record.Level < slog.LevelWarn {
		return err
	}
	rec := recorderFrom(ctx)
	if rec == nil {
		return err
	}
	e := Event{Time: record.Time, Name: SystemWarn, Message: record.Message, Attrs: Attrs{}}
	if record.Level >= slog.LevelError {
		e.Name = SystemError
	}
	add := func(a slog.Attr) bool {
		if a.Key != "request_id" {
			e.Attrs[a.Key] = a.Value.Resolve().String()
		}
		return true
	}
	for _, a := range h.attrs {
		add(a)
	}
	record.Attrs(add)
	rec.fromLog(ctx, e)
	return err
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{json: h.json.WithAttrs(attrs), attrs: append(append([]slog.Attr{}, h.attrs...), attrs...)}
}

func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{json: h.json.WithGroup(name), attrs: h.attrs}
}
