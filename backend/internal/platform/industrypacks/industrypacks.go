// Package industrypacks holds the industry starter packs a company can apply:
// the apps each turns on and the bundles it creates (receipt templates,
// business rule drafts, switched-off workflows). packs.json is generated from
// the @linearbits/industry-packs add-on (addons/industry-packs) by
// scripts/generators/build-erp-packs.mjs; do not edit it by hand. A
// module that creates bundles of a kind implements Installer, and the
// platform's pack endpoint applies a pack through those modules.
package industrypacks

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
)

// The bundle kinds a pack can hold.
const (
	KindReceiptTemplate = "receipt_template"
	KindWorkflow        = "workflow"
	KindLogic           = "logic"
)

// ReceiptTemplate is what a receipt template bundle prints.
type ReceiptTemplate struct {
	PaperSize          string  `json:"paperSize"`
	FontSize           string  `json:"fontSize"`
	HeaderText         *string `json:"headerText"`
	FooterText         *string `json:"footerText"`
	PromotionalMessage *string `json:"promotionalMessage"`
	ShowCompanyLogo    bool    `json:"showCompanyLogo"`
	ShowBarcode        bool    `json:"showBarcode"`
	ShowCustomerInfo   bool    `json:"showCustomerInfo"`
	ShowCashierName    bool    `json:"showCashierName"`
}

// Bundle is one thing a pack creates in a company. Receipt is set for a
// receipt template; Template names the built-in workflow or logic template,
// and LogicKey the business rule a logic template is for.
type Bundle struct {
	ID          string           `json:"id"`
	Kind        string           `json:"kind"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Receipt     *ReceiptTemplate `json:"receipt,omitempty"`
	Template    string           `json:"template,omitempty"`
	LogicKey    string           `json:"logicKey,omitempty"`
}

// Pack is a starter pack for one kind of business.
type Pack struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Industries      []string `json:"industries"`
	RequiredModules []string `json:"requiredModules"`
	BundleIDs       []string `json:"bundleIds"`
}

// Catalog is every pack and the bundles they reference. Callers must not
// modify it.
type Catalog struct {
	Package string   `json:"package"`
	Version string   `json:"version"`
	Packs   []Pack   `json:"packs"`
	Bundles []Bundle `json:"bundles"`
}

//go:embed packs.json
var packsJSON []byte

var catalog = func() *Catalog {
	var c Catalog
	if err := json.Unmarshal(packsJSON, &c); err != nil {
		panic(fmt.Sprintf("industrypacks: %v", err))
	}
	return &c
}()

// All is the catalog the ERP ships.
func All() *Catalog { return catalog }

// Pack finds a pack by id.
func (c *Catalog) Pack(id string) (Pack, bool) {
	for _, p := range c.Packs {
		if p.ID == id {
			return p, true
		}
	}
	return Pack{}, false
}

// Bundle finds a bundle by id.
func (c *Catalog) Bundle(id string) (Bundle, bool) {
	for _, b := range c.Bundles {
		if b.ID == id {
			return b, true
		}
	}
	return Bundle{}, false
}

// What applying an app or a bundle of a pack did. Failed is an error other
// than a refusal; applying the pack again retries it.
const (
	StatusApplied        = "applied"
	StatusAlreadyPresent = "already_present"
	StatusSkipped        = "skipped"
	StatusFailed         = "failed"
)

// Outcome is what installing a bundle did; Reason says why it was skipped,
// or what to do next.
type Outcome struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// Installer is implemented by a module that creates the bundles of some
// kinds. InstallPackBundle creates bundle in the company of ctx's scope
// unless the company has it already; language is the applying person's
// interface language ("ar", "en"), for texts a bundle installs.
// PackBundleApp is the app whose work bundle configures, which must be on
// for the bundle to apply, or "" when that is the installer's own app.
type Installer interface {
	PackBundleKinds() []string
	PackBundleApp(bundle Bundle) string
	InstallPackBundle(ctx context.Context, bundle Bundle, language string) (Outcome, error)
}
