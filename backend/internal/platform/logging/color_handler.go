package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/term"
)

// ANSI color codes.
const (
	colorReset      = "\033[0m"
	colorRed        = "\033[31m"
	colorYellow     = "\033[33m"
	colorBlue       = "\033[34m"
	colorCyan       = "\033[36m"
	colorGray       = "\033[90m"
	colorGreen      = "\033[32m"
	colorMagenta    = "\033[35m"
	colorBold       = "\033[1m"
	colorItalic     = "\033[3m"
	colorBrightCyan = "\033[96m"
	colorBrightRed  = "\033[91m"
	colorWhite      = "\033[97m"
)

// ColorHandler is a slog handler that outputs colored text for development.
type ColorHandler struct {
	w         io.Writer
	level     *slog.LevelVar
	opts      *ColorHandlerOptions
	groups    []string
	withAttrs []slog.Attr
}

type ColorHandlerOptions struct {
	Level     slog.Level
	LevelVar  *slog.LevelVar
	AddSource bool
}

// NewColorHandler creates a new color handler for development.
func NewColorHandler(w io.Writer, opts *ColorHandlerOptions) *ColorHandler {
	if opts == nil {
		opts = &ColorHandlerOptions{
			Level:     slog.LevelInfo,
			AddSource: false,
		}
	}
	lvlVar := opts.LevelVar
	if lvlVar == nil {
		lvlVar = &slog.LevelVar{}
		lvlVar.Set(opts.Level)
	}
	return &ColorHandler{
		w:         w,
		level:     lvlVar,
		opts:      opts,
		withAttrs: nil,
	}
}

func (h *ColorHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *ColorHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, a := range h.withAttrs {
		r.AddAttrs(a)
	}

	buf := make([]byte, 0, 1024)

	// Timestamp - Subtle
	timestamp := r.Time.Format("15:04:05.000")
	buf = append(buf, colorGray...)
	buf = append(buf, timestamp...)
	buf = append(buf, colorReset...)
	buf = append(buf, " "...)

	// Level - Boxed/Bold
	levelColor := h.levelColor(r.Level)
	buf = append(buf, levelColor...)
	buf = append(buf, colorBold...)
	buf = append(buf, fmt.Sprintf(" %-5s ", r.Level.String())...)
	buf = append(buf, colorReset...)
	buf = append(buf, " "...)

	// Message - Primary focus
	buf = append(buf, colorWhite...)
	buf = append(buf, colorBold...)
	buf = append(buf, r.Message...)
	buf = append(buf, colorReset...)

	// Attributes
	if r.NumAttrs() > 0 {
		buf = append(buf, "  "...)
		first := true
		r.Attrs(func(a slog.Attr) bool {
			a = sanitizeAttr(a)
			if a.Key == "" {
				return true
			}
			if !first {
				buf = append(buf, " "...)
			}
			first = false

			// Highlight specific keys
			keyColor := colorCyan
			if IsSensitiveKey(a.Key) {
				keyColor = colorYellow
			}

			buf = append(buf, keyColor...)
			buf = append(buf, a.Key...)
			buf = append(buf, colorReset...)
			buf = append(buf, colorGray...)
			buf = append(buf, "="...)
			buf = append(buf, colorReset...)
			buf = append(buf, h.formatValue(a.Value)...)
			return true
		})
	}

	// Source location - Dimmed at the end
	if h.opts.AddSource && r.PC != 0 {
		fs := runtime.CallersFrames([]uintptr{r.PC})
		f, _ := fs.Next()
		if f.File != "" {
			buf = append(buf, "  "...)
			buf = append(buf, colorGray...)
			buf = append(buf, colorItalic...)
			buf = append(buf, fmt.Sprintf("[%s:%d]", shortFile(f.File), f.Line)...)
			buf = append(buf, colorReset...)
		}
	}

	buf = append(buf, "\n"...)
	_, err := h.w.Write(buf)
	return err
}

func (h *ColorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, len(h.withAttrs)+len(attrs))
	copy(merged, h.withAttrs)
	copy(merged[len(h.withAttrs):], attrs)
	return &ColorHandler{
		w:         h.w,
		level:     h.level,
		opts:      h.opts,
		groups:    h.groups,
		withAttrs: merged,
	}
}

func (h *ColorHandler) WithGroup(name string) slog.Handler {
	return &ColorHandler{
		w:         h.w,
		level:     h.level,
		opts:      h.opts,
		groups:    append(h.groups, name),
		withAttrs: h.withAttrs,
	}
}

func (h *ColorHandler) levelColor(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return colorRed
	case level >= slog.LevelWarn:
		return colorYellow
	case level >= slog.LevelInfo:
		return colorGreen
	default:
		return colorBlue
	}
}

func (h *ColorHandler) formatValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindString:
		s := v.String()
		if IsSensitiveKey(s) {
			return colorYellow + "[redacted]" + colorReset
		}
		// Special handling for multi-line strings or long strings
		if strings.Contains(s, "\n") {
			return colorBrightCyan + "[multi-line string]" + colorReset
		}
		return colorBrightCyan + fmt.Sprintf("%q", s) + colorReset
	case slog.KindInt64:
		return colorGreen + fmt.Sprintf("%d", v.Int64()) + colorReset
	case slog.KindUint64:
		return colorGreen + fmt.Sprintf("%d", v.Uint64()) + colorReset
	case slog.KindFloat64:
		return colorGreen + fmt.Sprintf("%g", v.Float64()) + colorReset
	case slog.KindBool:
		color := colorRed
		if v.Bool() {
			color = colorGreen
		}
		return color + fmt.Sprintf("%t", v.Bool()) + colorReset
	case slog.KindDuration:
		return colorMagenta + v.Duration().String() + colorReset
	case slog.KindTime:
		return colorBlue + v.Time().Format("15:04:05") + colorReset
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return colorBrightRed + colorBold + err.Error() + colorReset
		}
		return fmt.Sprintf("%v", v.Any())
	default:
		return fmt.Sprintf("%v", v)
	}
}

func shortFile(file string) string {
	// Show only the last two path components
	parts := []string{}
	for i := len(file) - 1; i >= 0; i-- {
		if file[i] == '/' || file[i] == '\\' {
			parts = append(parts, file[i+1:])
			if len(parts) >= 2 {
				break
			}
			file = file[:i]
		}
	}
	if len(parts) == 0 {
		return file
	}
	slices.Reverse(parts)
	return strings.Join(parts, "/")
}

// ShouldUseColorForDevelopment is true when colored dev logs are appropriate: a real
// TTY (not a container/log pipe) and the user has not disabled color. Railway and
// other hosts capture stdout as a pipe, so this returns false there and log output
// stays plain JSON without ANSI noise in the dashboard.
func ShouldUseColorForDevelopment() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CI"))) {
	case "1", "true", "yes":
		return false
	}
	return term.IsTerminal(int(os.Stdout.Fd()))
}
