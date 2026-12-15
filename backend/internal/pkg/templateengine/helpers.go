package templateengine

import (
	"sync"

	"github.com/aymerick/raymond"
)

var registerHelpersOnce sync.Once

// RegisterHelpers registers all custom Handlebars helpers with raymond.
// Must be called once at startup (HandlebarsEngine.NewHandlebarsEngine calls this).
func RegisterHelpers() {
	registerHelpersOnce.Do(registerHelpersImpl)
}

func registerHelpersImpl() {
	registerCurrencyHelpers()
	registerDateHelpers()
	registerStringHelpers()
	registerHelper("lineNumber", func(index int) int { return index + 1 })
	registerConditionalHelpers()
	registerMediaHelpers()
}

func registerHelper(name string, helper any) {
	raymond.RegisterHelper(name, helper)
}
