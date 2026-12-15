// Package templateengine renders a company's document templates
// (Handlebars) with the document context the templates module builds on the
// server.
package templateengine

import (
	"context"
	"fmt"
	"regexp"
)

// Engine renders Handlebars content with a context.
type Engine interface {
	// Render interpolates content with vars, with extra partials (e.g. the
	// company's) layered over the built-in ones.
	Render(ctx context.Context, content string, vars map[string]any, extra map[string]string) (string, error)
	// Validate checks the syntax and refuses unescaped output.
	Validate(content string) error
}

// TemplatePartial is a named, reusable Handlebars snippet.
type TemplatePartial struct {
	ID          string `json:"id"          db:"id"`
	TenantID    string `json:"tenant_id"   db:"tenant_id"`
	CompanyID   string `json:"company_id"  db:"company_id"`
	Name        string `json:"name"        db:"name"`
	Content     string `json:"content"     db:"content"`
	Description string `json:"description" db:"description"`
}

// rawOutput matches Handlebars' unescaped forms ({{{ }}} and {{& }}): a
// company template never writes document data unescaped.
var rawOutput = regexp.MustCompile(`\{\{\{|\{\{~?\s*&`)

// checkEscaped refuses content with unescaped output.
func checkEscaped(content string) error {
	if rawOutput.MatchString(content) {
		return fmt.Errorf("templates cannot use unescaped output ({{{ }}} or {{& }}); use {{ }}")
	}
	return nil
}
