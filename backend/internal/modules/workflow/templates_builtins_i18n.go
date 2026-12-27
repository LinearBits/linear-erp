package workflow

import (
	"strings"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A built-in template is written in English. A workflow made from one is the
// company's own from then on: its step names are what the canvas, the run
// history and the failure messages show, and its titles and messages are what
// the staff read in their bell, their tasks and their mail. So a company that
// works in Arabic gets the Arabic template: the same steps, wiring, variables
// and conditions, with every text a person reads in Arabic
// (templates_builtins_ar.go). The language is the installer's, sent with the
// install request; a language the built-ins are not written in installs the
// English one.

// templateTextInputs are the inputs of a step that hold text people read.
// Everything else in a step (record types, conditions, ids, variables on their
// own) is the same in every language.
var templateTextInputs = map[string]bool{
	"title": true, "message": true, "description": true, "subject": true, "text": true,
}

// templateLanguage is the language a template installs in for a requested
// language tag ("ar", "ar-EG", "AR_eg"): "ar", or "" for the English original.
func templateLanguage(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "ar" || strings.HasPrefix(tag, "ar-") || strings.HasPrefix(tag, "ar_") {
		return "ar"
	}
	return ""
}

// templateTexts lists every text of a template a person reads, in the order
// the template defines them: its description, its step names and the text
// inputs of its steps that are set.
func templateTexts(tpl *wftypes.WorkflowTemplate) []string {
	var out []string
	add := func(text string) {
		if strings.TrimSpace(text) != "" {
			out = append(out, text)
		}
	}
	add(tpl.Description)
	for _, node := range tpl.Nodes {
		add(node.Name)
		for _, input := range node.Inputs {
			if text, ok := input.Value.(string); ok && templateTextInputs[input.Name] {
				add(text)
			}
		}
	}
	return out
}

// builtinArabicText is the Arabic of a built-in template's text.
func builtinArabicText(text string) (string, bool) {
	for _, texts := range []map[string]string{builtinTemplateTextsAr, shopTemplateTextsAr, supplyTemplateTextsAr, officeTemplateTextsAr} {
		if translated, ok := texts[text]; ok {
			return translated, true
		}
	}
	return "", false
}

// localizedTemplate returns the template in the language asked for: a copy
// with its description, step names and step texts translated, or tpl itself
// for English and for a template that is not a built-in (a company's own
// template is in the words its author wrote). A text without a translation
// stays as it is.
func localizedTemplate(tpl *wftypes.WorkflowTemplate, language string) *wftypes.WorkflowTemplate {
	if tpl == nil || !tpl.Builtin || templateLanguage(language) != "ar" {
		return tpl
	}
	translate := func(text string) string {
		if translated, ok := builtinArabicText(text); ok {
			return translated
		}
		return text
	}
	out := *tpl
	out.Description = translate(tpl.Description)
	out.Nodes = make([]wftypes.Node, len(tpl.Nodes))
	for i, node := range tpl.Nodes {
		node.Name = translate(node.Name)
		inputs := make([]wftypes.Parameter, len(node.Inputs))
		copy(inputs, node.Inputs)
		for j := range inputs {
			if text, ok := inputs[j].Value.(string); ok && templateTextInputs[inputs[j].Name] {
				inputs[j].Value = translate(text)
			}
		}
		node.Inputs = inputs
		out.Nodes[i] = node
	}
	return &out
}
