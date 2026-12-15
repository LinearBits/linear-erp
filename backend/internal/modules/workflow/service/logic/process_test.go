package logic

import "testing"

func TestCatalogIsProcess(t *testing.T) {
	s := &Service{hooks: Hooks{CatalogEntryByKey: func(key string) *CatalogEntry {
		switch key {
		case "approval.route", "pos.session.close":
			return &CatalogEntry{Kind: "process"}
		case "pricing.resolve":
			return &CatalogEntry{Representation: "table"}
		default:
			return nil
		}
	}}}
	if !s.CatalogIsProcess("approval.route") {
		t.Fatal("expected approval.route to be process-class")
	}
	if !s.CatalogIsProcess("pos.session.close") {
		t.Fatal("expected pos.session.close to be process-class")
	}
	if s.CatalogIsProcess("pricing.resolve") {
		t.Fatal("pricing.resolve should not be process-class")
	}
}
