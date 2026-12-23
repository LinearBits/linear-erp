package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type contextKey string

const (
	FieldRequestID           = "request_id"
	FieldTraceID             = "trace_id"
	FieldTraceState          = "trace_state"
	FieldTenantID            = "tenant_id"
	FieldCompanyID           = "company_id"
	FieldUserID              = "user_id"
	FieldModule              = "module"
	FieldOperation           = "operation"
	FieldRequestPhase        = "request_phase"
	FieldService             = "service"
	FieldEnv                 = "env"
	FieldBuildSHA            = "build_sha"
	FieldInstanceID          = "instance_id"
	FieldImpersonatorID      = "impersonator_id"
	FieldImpersonatorRole    = "impersonator_role"
	FieldIsImpersonated      = "is_impersonated"
	FieldImpersonationReason = "impersonation_reason"
)

const (
	requestIDKey           contextKey = "request_id"
	traceIDKey             contextKey = "trace_id"
	traceStateKey          contextKey = "trace_state"
	tenantIDKey            contextKey = "tenant_id"
	companyIDKey           contextKey = "company_id"
	userIDKey              contextKey = "user_id"
	moduleKey              contextKey = "module"
	operationKey           contextKey = "operation"
	phaseKey               contextKey = "request_phase"
	logExtrasKey           contextKey = "log_extras"
	loggerKey              contextKey = "ctx_logger"
	impersonatorIDKey      contextKey = "impersonator_id"
	impersonatorRoleKey    contextKey = "impersonator_role"
	impersonationReasonKey contextKey = "impersonation_reason"
)

var (
	serviceName = "linearbits-go-backend"
	environment = "development"
	buildSHA    = "unknown"
	instanceID  = "unknown"
	levelVar    = &slog.LevelVar{}

	burstMu       sync.Mutex
	burstCounters = map[string]int{}
	burstOrder    = make([]string, 0, maxBurstCounterEntries)
	burstLastGC   = time.Now()

	// errorLogBurstEvery: 1 = log every repeated failure signature (default);
	// N>1 = emit at most one log per N identical signatures for ShouldSampleError call sites.
	errorLogBurstEvery atomic.Int32
)

// Config defines the logging configuration.
type Config struct {
	Level      string
	Service    string
	Env        string
	BuildSHA   string
	InstanceID string
	// ExtraHandlers receives a copy of each structured log record.
	// Handlers are wrapped in sanitization before emit.
	ExtraHandlers []slog.Handler
	// LocalDev enables colored console output if true and output is a TTY.
	LocalDev bool
	// ShrinkConsole keeps console output to essential attrs (message + key context fields).
	// This only affects the base stdout handler; extra handlers still receive full records.
	ShrinkConsole bool
	// AddSource includes file:line in records for non-production environments or debug level.
	AddSource   bool
	ConsoleMode string
	// FilePath defines an optional file sink path. Empty disables file logging.
	FilePath string
	// FileLevel applies to the dedicated file handler (defaults to debug).
	FileLevel string
}

const (
	maxBurstCounterEntries = 5000
	burstCounterGCInterval = 5 * time.Minute
	logSchemaVersion       = "1"
)

func init() {
	errorLogBurstEvery.Store(1)
}

// ConfigureErrorLogBurstEvery sets the global minimum burst interval for [ShouldSampleError].
// N<=1 disables sampling (every matching signature logs every time). N>1 applies burst
// throttling with an effective interval of max(N, burstEvery) per call site.
func ConfigureErrorLogBurstEvery(n int) {
	if n < 1 {
		n = 1
	}
	errorLogBurstEvery.Store(int32(n))
}

// LogEveryFailure reports whether global config requires logging every failure
// ([ConfigureErrorLogBurstEvery] <= 1).
func LogEveryFailure() bool {
	return errorLogBurstEvery.Load() <= 1
}

// ShouldSampleError returns true while limiting repeated identical error logs.
func ShouldSampleError(signature string, burstEvery int) bool {
	if LogEveryFailure() {
		return true
	}
	if burstEvery < 1 {
		burstEvery = 1
	}
	g := int(errorLogBurstEvery.Load())
	effective := burstEvery
	if g > effective {
		effective = g
	}
	if effective <= 1 {
		return true
	}
	burstEvery = effective
	burstMu.Lock()
	defer burstMu.Unlock()
	if time.Since(burstLastGC) > burstCounterGCInterval || len(burstCounters) > maxBurstCounterEntries {
		burstCounters = map[string]int{}
		burstOrder = burstOrder[:0]
		burstLastGC = time.Now()
	}
	if _, exists := burstCounters[signature]; !exists {
		burstOrder = append(burstOrder, signature)
		if len(burstOrder) > maxBurstCounterEntries {
			overflow := len(burstOrder) - maxBurstCounterEntries
			for _, evictKey := range burstOrder[:overflow] {
				delete(burstCounters, evictKey)
			}
			burstOrder = append([]string(nil), burstOrder[overflow:]...)
		}
	}
	burstCounters[signature]++
	return burstCounters[signature]%burstEvery == 1
}

func parseLogLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "info":
		fallthrough
	default:
		return slog.LevelInfo
	}
}

// Configure applies a specific Config to the global logger.
func Configure(cfg Config) {
	if strings.TrimSpace(cfg.Service) != "" {
		serviceName = cfg.Service
	}
	if strings.TrimSpace(cfg.Env) != "" {
		environment = cfg.Env
	}
	if strings.TrimSpace(cfg.BuildSHA) != "" {
		buildSHA = cfg.BuildSHA
	}
	if strings.TrimSpace(cfg.InstanceID) != "" {
		instanceID = cfg.InstanceID
	}

	lvl := parseLogLevel(cfg.Level)
	fileLevel := parseLogLevel(cfg.FileLevel)
	levelVar.Set(lvl)
	consoleMode := strings.ToLower(strings.TrimSpace(cfg.ConsoleMode))
	if consoleMode == "" {
		consoleMode = "full"
	}

	concise := cfg.ShrinkConsole || consoleMode == "concise"
	addSource := cfg.AddSource && !concise

	var sinkHandlers []slog.Handler
	if consoleMode != "silent" {
		var baseHandler slog.Handler
		if cfg.LocalDev {
			opts := &ColorHandlerOptions{
				Level:     lvl,
				LevelVar:  levelVar,
				AddSource: addSource,
			}
			baseHandler = NewColorHandler(os.Stdout, opts)
		} else {
			baseHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
				Level:     levelVar,
				AddSource: addSource,
				ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
					return sanitizeAttr(attr)
				},
			})
		}
		if concise {
			baseHandler = NewEssentialConsoleHandler(baseHandler)
		}
		sinkHandlers = append(sinkHandlers, baseHandler)
	}

	if strings.TrimSpace(cfg.FilePath) != "" {
		logFile, fileErr := os.OpenFile(cfg.FilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if fileErr == nil {
			fileHandler := slog.NewJSONHandler(logFile, &slog.HandlerOptions{
				Level:     fileLevel,
				AddSource: cfg.AddSource,
				ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
					return sanitizeAttrNoTrim(attr)
				},
			})
			sinkHandlers = append(sinkHandlers, NewUntruncatedSanitizingHandler(fileHandler))
		} else {
			fmt.Fprintf(os.Stderr, "logging: open log file failed: path=%q err=%v\n", cfg.FilePath, fileErr)
		}
	}
	for _, extra := range cfg.ExtraHandlers {
		if extra != nil {
			sinkHandlers = append(sinkHandlers, NewUntruncatedSanitizingHandler(extra))
		}
	}
	if len(sinkHandlers) == 0 {
		sinkHandlers = append(sinkHandlers, slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{
			Level: levelVar,
		}))
	}
	sinkHandler := NewFanoutHandler(sinkHandlers...)

	sourceMin := slog.LevelWarn
	if lvl == slog.LevelDebug {
		sourceMin = slog.LevelDebug
	}

	// Chain handlers: Trace -> Context -> SourceLevel (if not local dev) -> Base
	handler := NewTraceHandler(NewContextAttrsHandler(sinkHandler))
	if !cfg.LocalDev {
		handler = NewTraceHandler(NewContextAttrsHandler(NewSourceLevelHandler(sinkHandler, sourceMin)))
	}

	slog.SetDefault(slog.New(handler))

	// Route stdlib "log" through the same slog handler chain with inferred severity.
	stdlog.SetPrefix("")
	stdlog.SetFlags(0)
	stdlog.SetOutput(newStdlibLogBridge(handler))
}

func SetLevel(level slog.Level) {
	levelVar.Set(level)
}

func GetLevel() slog.Level {
	return levelVar.Level()
}

func DomainEvent(ctx context.Context, event string, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String(FieldEvent, event),
		slog.String(FieldEventCategory, "domain"),
		slog.String(FieldSeverity, NormalizeSeverity(slog.LevelInfo)),
	}, attrs...)
	// Use event name as the primary message
	L(ctx).LogAttrs(ctx, slog.LevelInfo, event, all...)
}

// InfraEvent records an infrastructure event. A failure that is only the caller
// giving up (a closed page, a server stopping) is recorded at info, so it never
// counts towards the error-rate alert; a timeout keeps its level.
func InfraEvent(ctx context.Context, level slog.Level, event string, attrs ...slog.Attr) {
	if level > slog.LevelInfo && gaveUp(ctx, attrs) {
		level = slog.LevelInfo
	}
	all := append([]slog.Attr{
		slog.String(FieldEvent, event),
		slog.String(FieldEventCategory, "infra"),
		slog.String(FieldSeverity, NormalizeSeverity(level)),
	}, attrs...)
	// Use event name as the primary message
	L(ctx).LogAttrs(ctx, level, event, all...)
}

// gaveUp reports whether ctx was canceled and the error in attrs is that
// cancellation, not a failure that happened beside it.
func gaveUp(ctx context.Context, attrs []slog.Attr) bool {
	if ctx == nil || !errors.Is(ctx.Err(), context.Canceled) {
		return false
	}
	return slices.ContainsFunc(attrs, func(a slog.Attr) bool {
		return a.Key == "error" && strings.Contains(a.Value.String(), context.Canceled.Error())
	})
}
