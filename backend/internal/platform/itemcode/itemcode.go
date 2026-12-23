// Package itemcode knows the public lists a product's classification code can
// come from, and how each list is named on an electronic invoice.
package itemcode

import (
	"regexp"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Product columns.
const (
	FieldCode = "item_code"
	FieldList = "item_code_list"
)

// Other is a list only the business and its customer know.
const Other = "other"

type list struct {
	name string
	// id is the list's code in UN/CEFACT 7143 (item type identification).
	id      string
	pattern *regexp.Regexp
	reads   string
}

var lists = map[string]list{
	"hs":     {"HS", "HS", regexp.MustCompile(`^\d{4}(\.?\d{2}){0,4}$`), "4 to 12 digits, such as 0901.21"},
	"cpv":    {"CPV", "STI", regexp.MustCompile(`^\d{8}(-\d)?$`), "8 digits and a check digit, such as 15861000-1"},
	"unspsc": {"UNSPSC", "TST", regexp.MustCompile(`^\d{8}(\d{2})?$`), "8 digits, such as 50201706"},
	Other:    {"other", "ZZZ", regexp.MustCompile(`^.{1,50}$`), "at most 50 characters"},
}

// ListID is how an electronic invoice names the list.
func ListID(name string) string {
	if l, ok := lists[name]; ok {
		return l.id
	}
	return lists[Other].id
}

// Tidy checks the code and the list of a product write and puts them in one
// form. A code without a list is of a list of the business's own; a product
// without a code has no list. A write that names only one of the two is
// completed from the stored product.
func Tidy(data, stored map[string]any) error {
	_, writesCode := data[FieldCode]
	_, writesList := data[FieldList]
	if !writesCode && !writesList {
		return nil
	}
	read := func(field string) string {
		if value, ok := data[field]; ok {
			text, _ := value.(string)
			return strings.TrimSpace(text)
		}
		text, _ := stored[field].(string)
		return strings.TrimSpace(text)
	}
	code, name := read(FieldCode), strings.ToLower(read(FieldList))
	if code == "" {
		data[FieldCode], data[FieldList] = nil, nil
		return nil
	}
	if name == "" {
		name = Other
	}
	l, ok := lists[name]
	if !ok {
		return apperr.Validation("the list of a classification code must be hs, cpv, unspsc or other")
	}
	if !l.pattern.MatchString(code) {
		if name == Other {
			return apperr.Validation("a classification code has " + l.reads)
		}
		return apperr.Validation("a " + l.name + " code has " + l.reads)
	}
	data[FieldCode], data[FieldList] = code, name
	return nil
}
