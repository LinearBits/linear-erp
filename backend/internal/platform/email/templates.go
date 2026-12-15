package email

import "html/template"

// Template names used by the renderer.
const (
	TemplateInvitation    = "invitation"
	TemplatePasswordReset = "password_reset"
	TemplateNotification  = "notification"
	TemplateWelcome       = "welcome"
)

// Product name in every message the platform sends on its own behalf.
const ProductName = "ERP Escape"

// Calm, light palette shared by every platform email (and by callers that
// build their own body inside WrapHTML): neutral greys and the product's
// green for the one action.
const (
	ColorCanvas     = "#f4f5f4"
	ColorSurface    = "#ffffff"
	ColorSurfaceAlt = "#f7f8f7"
	ColorBorder     = "#e3e6e4"
	ColorText       = "#16181a"
	ColorMuted      = "#4a5250"
	ColorFaint      = "#8b9390"
	ColorAccent     = "#0a7150"
	colorMark       = "#0b2522"
	colorMarkInk    = "#3ad07f"
)

// InvitationData holds variables for the invitation email template.
type InvitationData struct {
	CompanyName   string
	InviterName   string
	InviteURL     string
	RecipientName string
}

// PasswordResetData holds variables for the password-reset email template.
type PasswordResetData struct {
	ResetURL  string
	UserName  string
	ExpiresIn string
}

// NotificationData holds variables for a generic notification email.
type NotificationData struct {
	Title      string
	Message    string
	ActionURL  string
	ActionText string
	// ManageURL opens the recipient's notification settings, where each
	// type's email can be turned off; empty leaves the line out.
	ManageURL string
}

// WelcomeData holds variables for the welcome email template.
type WelcomeData struct {
	CompanyName string
	UserName    string
	LoginURL    string
	// WorkspaceAddress is the workspace's own address (https://acme.erpescape.com),
	// where its people sign in; empty leaves the line out.
	WorkspaceAddress string
}

// Shared chrome: light canvas, white card, ERP Escape wordmark and footer.
// {{BODY}} is replaced once before parse — not a go template action.
var baseLayout = `<!DOCTYPE html>
<html lang="en" xmlns="http://www.w3.org/1999/xhtml">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width,initial-scale=1.0">
  <meta name="color-scheme" content="light">
  <meta name="supported-color-schemes" content="light">
  <title>` + ProductName + `</title>
  <!--[if mso]><style type="text/css">body,table,td{font-family:Arial,Helvetica,sans-serif!important}</style><![endif]-->
</head>
<body style="margin:0;padding:0;background-color:` + ColorCanvas + `;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;-webkit-font-smoothing:antialiased">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="` + ColorCanvas + `" style="background-color:` + ColorCanvas + `">
    <tr>
      <td align="center" style="padding:32px 16px">
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:560px;margin:0 auto">
          <tr>
            <td style="padding:0 4px 16px">
              <table role="presentation" cellpadding="0" cellspacing="0" border="0">
                <tr>
                  <td style="width:24px;height:24px;border-radius:6px;background-color:` + colorMark + `;text-align:center;vertical-align:middle;font-size:13px;font-weight:700;color:` + colorMarkInk + `">E</td>
                  <td style="padding-left:8px;vertical-align:middle;font-size:14px;font-weight:600;color:` + ColorText + `">` + ProductName + `</td>
                </tr>
              </table>
            </td>
          </tr>
          <tr>
            <td bgcolor="` + ColorSurface + `" style="background-color:` + ColorSurface + `;border:1px solid ` + ColorBorder + `;border-radius:12px;padding:28px 28px">{{BODY}}</td>
          </tr>
          <tr>
            <td style="padding:16px 4px 0;text-align:center">
              <p style="margin:0;color:` + ColorFaint + `;font-size:11px;line-height:1.5">Sent by ` + ProductName + `.</p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`

func ctaButton(href, label string) string {
	return `<table role="presentation" cellpadding="0" cellspacing="0" border="0">
  <tr>
    <td bgcolor="` + ColorAccent + `" style="background-color:` + ColorAccent + `;border-radius:8px">
      <a href="` + href + `" style="display:inline-block;padding:10px 18px;font-size:14px;font-weight:600;color:#ffffff;text-decoration:none">` + label + `</a>
    </td>
  </tr>
</table>`
}

const (
	headingStyle = `margin:0 0 12px;color:` + ColorText + `;font-size:20px;font-weight:600;line-height:1.3`
	bodyStyle    = `margin:0 0 16px;color:` + ColorMuted + `;font-size:14px;line-height:1.6`
	noteStyle    = `margin:20px 0 0;color:` + ColorFaint + `;font-size:12px;line-height:1.5`
)

func mustParseTemplate(name, body string) *template.Template {
	full := replaceOnce(baseLayout, "{{BODY}}", body)
	return template.Must(template.New(name).Parse(full))
}

func replaceOnce(s, old, new string) string {
	i := len(s)
	for j := 0; j+len(old) <= len(s); j++ {
		if s[j:j+len(old)] == old {
			i = j
			break
		}
	}
	if i == len(s) {
		return s
	}
	return s[:i] + new + s[i+len(old):]
}

// WrapHTML places inner markup inside the branded email shell.
func WrapHTML(inner string) string {
	return replaceOnce(baseLayout, "{{BODY}}", inner)
}

var templates = map[string]*template.Template{
	TemplateInvitation: mustParseTemplate(TemplateInvitation, `
    <h1 style="`+headingStyle+`">Join {{.CompanyName}} on `+ProductName+`</h1>
    <p style="`+bodyStyle+`">Hi{{if .RecipientName}} {{.RecipientName}}{{end}},</p>
    <p style="`+bodyStyle+`">{{if .InviterName}}{{.InviterName}} has invited you{{else}}You have been invited{{end}} to join <strong style="color:`+ColorText+`">{{.CompanyName}}</strong>. Accept the invitation to set your password and sign in.</p>
    `+ctaButton("{{.InviteURL}}", "Accept invitation")+`
    <p style="`+noteStyle+`">If you did not expect this invitation, you can ignore this email.</p>
  `),

	TemplatePasswordReset: mustParseTemplate(TemplatePasswordReset, `
    <h1 style="`+headingStyle+`">Reset your password</h1>
    <p style="`+bodyStyle+`">Hi{{if .UserName}} {{.UserName}}{{end}},</p>
    <p style="`+bodyStyle+`">We received a request to reset your `+ProductName+` password. Use the button below to choose a new one.{{if .ExpiresIn}} The link expires in {{.ExpiresIn}}.{{end}}</p>
    `+ctaButton("{{.ResetURL}}", "Reset password")+`
    <p style="`+noteStyle+`">If you did not ask to reset your password, you can ignore this email. Your password stays the same.</p>
  `),

	TemplateNotification: mustParseTemplate(TemplateNotification, `
    <h1 style="`+headingStyle+`">{{.Title}}</h1>
    <p style="`+bodyStyle+`">{{.Message}}</p>
    {{if .ActionURL}}`+ctaButton("{{.ActionURL}}", "{{if .ActionText}}{{.ActionText}}{{else}}View details{{end}}")+`{{end}}
    {{if .ManageURL}}<p style="`+noteStyle+`"><a href="{{.ManageURL}}" style="color:`+ColorMuted+`">Choose which notifications reach you by email</a></p>{{end}}
  `),

	TemplateWelcome: mustParseTemplate(TemplateWelcome, `
    <h1 style="`+headingStyle+`">Welcome to {{.CompanyName}}</h1>
    <p style="`+bodyStyle+`">Hi{{if .UserName}} {{.UserName}}{{end}},</p>
    <p style="`+bodyStyle+`">Your account for <strong style="color:`+ColorText+`">{{.CompanyName}}</strong> is ready.</p>
    {{if .WorkspaceAddress}}<p style="`+bodyStyle+`">Your workspace address is <a href="{{.WorkspaceAddress}}" style="color:`+ColorAccent+`">{{.WorkspaceAddress}}</a>. You and your team sign in there.</p>{{end}}
    `+ctaButton("{{.LoginURL}}", "Sign in")+`
  `),
}
