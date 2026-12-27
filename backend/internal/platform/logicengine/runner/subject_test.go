package runner

import "testing"

func TestADecisionIsAboutTheRecordNamedUnlessSomebodyOnlyAsks(t *testing.T) {
	if subject, decides := SubjectOf(t.Context()); subject != (Subject{}) || !decides {
		t.Errorf("without a record: %+v, %v, want a decision about none", subject, decides)
	}
	sale := ForRecord(t.Context(), "Sale", "s-1")
	if subject, decides := SubjectOf(sale); subject != (Subject{Entity: "Sale", ID: "s-1"}) || !decides {
		t.Errorf("with a record: %+v, %v", subject, decides)
	}
	if subject, _ := SubjectOf(ForRecord(sale, "Invoice", "inv-1")); subject.ID != "inv-1" {
		t.Errorf("the record named last counts, got %+v", subject)
	}
	if subject, decides := SubjectOf(ForRecord(OnlyAsking(sale), "Sale", "s-1")); subject != (Subject{}) || decides {
		t.Errorf("only asked: %+v, %v, want no decision", subject, decides)
	}
}
