package vocab

import "testing"

func TestNormalise(t *testing.T) {
	cases := []struct{ field, raw, want string }{
		{"Decision", "  Grant Permission              ", "GRANTED"},
		{"Decision", "CONDITIONAL", "GRANTED_CONDITIONAL"},
		{"Decision", "GRANT PERMISSION & REFUSE PERMISSION", "SPLIT"},
		{"Decision", "APPLICATION DECLARED INVA", "INVALID"}, // truncated at 25 chars in the source
		{"Decision", "S5 DEC NOT EXEMPT", "NOT_EXEMPT"},
		{"Decision", "", "NONE"},
		{"ApplicationStatus", "APPLICATION FINALISED", "FINALISED"},
		{"ApplicationStatus", "Appeal Decided ACP - Case Closed", "APPEAL_DECIDED"},
		{"ApplicationType", "Permission for Retention", "RETENTION"},
		{"ApplicationType", "PERMISSION AND RETENTION", "PERMISSION_AND_RETENTION"},
		{"ApplicationType", "Declaration of Exemption Sect. 5", "EXEMPTION_OR_SECTION5"},
		{"ApplicationType", "QUARRY REGISTRATION", ""}, // never guessed
	}
	for _, c := range cases {
		v, err := Load(c.field)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.Normalise(c.raw).Code; got != c.want {
			t.Errorf("%s %q = %q, want %q", c.field, c.raw, got, c.want)
		}
	}
}

func TestAllVocabulariesLoad(t *testing.T) {
	if len(Fields()) != 3 {
		t.Fatalf("fields: %v", Fields())
	}
}
