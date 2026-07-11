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
