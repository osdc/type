package run

import (
	"testing"

	"github.com/osdc/type/internal/anticheat"
)

func TestGradeRunAcceptedReasonsAreEmptySlice(t *testing.T) {
	grade := GradeRun("hi", []anticheat.Keystroke{{K: "h", T: 0}, {K: "i", T: 200}}, true, 0, 0)
	if grade.Reasons == nil || len(grade.Reasons) != 0 {
		t.Fatalf("Reasons = %#v", grade.Reasons)
	}
}

func TestGradeRunTimeModeStartsAtFirstKeystroke(t *testing.T) {
	grade := GradeRun("abc", []anticheat.Keystroke{{K: "a", T: 5000}, {K: "b", T: 15000}, {K: "c", T: 15001}}, true, 0, 10000)
	if grade.Correct != 2 || grade.Incorrect != 0 || grade.DurationMs != 10000 {
		t.Fatalf("GradeRun = %+v", grade)
	}
}

func TestGradeRunWordModeUsesActiveKeystrokeSpan(t *testing.T) {
	grade := GradeRun("ab", []anticheat.Keystroke{{K: "a", T: 5000}, {K: "b", T: 15000}}, true, 0, 0)
	if grade.DurationMs != 10000 {
		t.Fatalf("DurationMs = %d, want 10000", grade.DurationMs)
	}
}
