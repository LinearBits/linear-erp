// Package spec provides composable specification objects for list filters,
// tenant scoping, and entity policy checks.
package spec

import "context"

// Specification evaluates whether a candidate satisfies a rule.
type Specification[T any] interface {
	IsSatisfiedBy(ctx context.Context, candidate T) bool
	And(other Specification[T]) Specification[T]
	Or(other Specification[T]) Specification[T]
	Not() Specification[T]
}

type specFunc[T any] func(ctx context.Context, candidate T) bool

func (f specFunc[T]) IsSatisfiedBy(ctx context.Context, candidate T) bool {
	return f(ctx, candidate)
}

func (f specFunc[T]) And(other Specification[T]) Specification[T] {
	return specFunc[T](func(ctx context.Context, c T) bool {
		return f.IsSatisfiedBy(ctx, c) && other.IsSatisfiedBy(ctx, c)
	})
}

func (f specFunc[T]) Or(other Specification[T]) Specification[T] {
	return specFunc[T](func(ctx context.Context, c T) bool {
		return f.IsSatisfiedBy(ctx, c) || other.IsSatisfiedBy(ctx, c)
	})
}

func (f specFunc[T]) Not() Specification[T] {
	return specFunc[T](func(ctx context.Context, c T) bool {
		return !f.IsSatisfiedBy(ctx, c)
	})
}

// Fn creates a specification from a predicate.
func Fn[T any](fn func(ctx context.Context, candidate T) bool) Specification[T] {
	return specFunc[T](fn)
}

// TenantScope ensures map payloads include the expected tenant_id.
func TenantScope[T ~map[string]any](tenantID string) Specification[T] {
	return Fn[T](func(_ context.Context, row T) bool {
		if tenantID == "" {
			return true
		}
		v, _ := row["tenant_id"].(string)
		return v == "" || v == tenantID
	})
}

// CompanyScope ensures map payloads include the expected company_id.
func CompanyScope[T ~map[string]any](companyID string) Specification[T] {
	return Fn[T](func(_ context.Context, row T) bool {
		if companyID == "" {
			return true
		}
		v, _ := row["company_id"].(string)
		return v == "" || v == companyID
	})
}

// Filter applies a specification to a slice.
func Filter[T any](ctx context.Context, items []T, spec Specification[T]) []T {
	out := make([]T, 0, len(items))
	for _, item := range items {
		if spec.IsSatisfiedBy(ctx, item) {
			out = append(out, item)
		}
	}
	return out
}
