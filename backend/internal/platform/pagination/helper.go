package pagination

const (
	DefaultPageSize   = 50
	MaxPageSize       = 500
	InternalScanBatch = 500
)

// Result represents a resolved pagination state.
type Result struct {
	Page   int32
	Size   int32
	Offset int32
}

// Resolve standardizes pagination parameters.
// If page <= 0, it defaults to 1.
// If size <= 0, it defaults to DefaultPageSize.
// If size > MaxPageSize, it is capped at MaxPageSize.
func Resolve(page, size int) Result {
	return ResolveWithMax(page, size, MaxPageSize)
}

// ResolveWithMax is like Resolve but allows specifying a custom max size.
func ResolveWithMax(page, size, max int) Result {
	p := page
	if p <= 0 {
		p = 1
	}

	s := size
	if s <= 0 {
		s = DefaultPageSize
	}

	limit := max
	if limit <= 0 {
		limit = MaxPageSize
	}

	if s > limit {
		s = limit
	}

	return Result{
		Page:   Int32Page(p),
		Size:   Int32Size(s),
		Offset: Int32Offset(p, s),
	}
}
