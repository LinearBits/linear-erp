package email

import (
	"bytes"
	"fmt"
)

// Renderer executes email templates with supplied data and returns rendered HTML.
type Renderer struct{}

// NewRenderer creates a Renderer. The templates are compiled at package init
// time so construction is cheap.
func NewRenderer() *Renderer {
	return &Renderer{}
}

// Render executes the named template with data and returns the resulting HTML
// string. data should be one of InvitationData, PasswordResetData,
// NotificationData, or WelcomeData — matching the template name.
func (r *Renderer) Render(templateName string, data any) (string, error) {
	tmpl, ok := templates[templateName]
	if !ok {
		return "", fmt.Errorf("email template %q not found", templateName)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("render template %q: %w", templateName, err)
	}
	return buf.String(), nil
}

// RenderInvitation is a convenience wrapper for the invitation template.
func (r *Renderer) RenderInvitation(data InvitationData) (string, error) {
	return r.Render(TemplateInvitation, data)
}

// RenderPasswordReset is a convenience wrapper for the password-reset template.
func (r *Renderer) RenderPasswordReset(data PasswordResetData) (string, error) {
	return r.Render(TemplatePasswordReset, data)
}

// RenderNotification is a convenience wrapper for the notification template.
func (r *Renderer) RenderNotification(data NotificationData) (string, error) {
	return r.Render(TemplateNotification, data)
}

// RenderWelcome is a convenience wrapper for the welcome template.
func (r *Renderer) RenderWelcome(data WelcomeData) (string, error) {
	return r.Render(TemplateWelcome, data)
}
