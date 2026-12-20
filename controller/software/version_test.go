package software

import "testing"

func TestMatchesVersionConstraint(t *testing.T) {
	tests := []struct {
		version string
		expr    string
		want    bool
	}{
		{version: "1.21.9", expr: ">=1.20.5", want: true},
		{version: "1.20.4", expr: ">=1.20.5", want: false},
		{version: "1.17.1", expr: ">=1.17 <=1.17.1", want: true},
		{version: "1.18", expr: ">=1.17 <=1.17.1", want: false},
		{version: "1.21.9-pre2", expr: "1.21.9", want: true},
		{version: "1.21.9", expr: "not-a-version", want: false},
	}
	for _, tt := range tests {
		if got := MatchesVersionConstraint(tt.version, tt.expr); got != tt.want {
			t.Errorf("MatchesVersionConstraint(%q, %q) = %v, want %v", tt.version, tt.expr, got, tt.want)
		}
	}
}

func TestValidateVersionConstraint(t *testing.T) {
	if err := ValidateVersionConstraint(">=1.17 <=1.17.1"); err != nil {
		t.Fatalf("valid constraint: %v", err)
	}
	if err := ValidateVersionConstraint(""); err == nil {
		t.Fatal("expected empty constraint to fail")
	}
	if err := ValidateVersionConstraint(">>>1.17"); err == nil {
		t.Fatal("expected unknown comparator to fail")
	}
}
