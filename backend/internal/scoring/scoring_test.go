package scoring

import (
	"math"
	"testing"
)

func almost(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestScoreAttemptNetWPM(t *testing.T) {
	// 250 correct chars in 60s => (250/5)/1 = 50 WPM, perfect accuracy.
	s := ScoreAttempt(AttemptResult{CorrectChars: 250, IncorrectChars: 0, DurationMs: 60000}, 0.9)
	if !almost(s.WPM, 50) {
		t.Errorf("WPM = %v, want 50", s.WPM)
	}
	if !almost(s.Accuracy, 1.0) {
		t.Errorf("Accuracy = %v, want 1.0", s.Accuracy)
	}
	if !almost(s.Score, 50) {
		t.Errorf("Score = %v, want 50", s.Score)
	}
}

func TestScoreAttemptExcludesErrorsFromWPM(t *testing.T) {
	// Only correct chars count toward WPM. 200 correct + 50 wrong in 60s => 40 WPM.
	s := ScoreAttempt(AttemptResult{CorrectChars: 200, IncorrectChars: 50, DurationMs: 60000}, 0.5)
	if !almost(s.WPM, 40) {
		t.Errorf("WPM = %v, want 40", s.WPM)
	}
	// accuracy = 200/250 = 0.8
	if !almost(s.Accuracy, 0.8) {
		t.Errorf("Accuracy = %v, want 0.8", s.Accuracy)
	}
}

func TestScoreAttemptAccuracyFloorZeroes(t *testing.T) {
	// accuracy 0.8 < floor 0.9 => score 0, but WPM still reported.
	s := ScoreAttempt(AttemptResult{CorrectChars: 200, IncorrectChars: 50, DurationMs: 60000}, 0.9)
	if s.Score != 0 {
		t.Errorf("Score = %v, want 0 (below floor)", s.Score)
	}
	if !almost(s.WPM, 40) {
		t.Errorf("WPM = %v, want 40 (still reported)", s.WPM)
	}
}

func TestScoreAttemptZeroDuration(t *testing.T) {
	s := ScoreAttempt(AttemptResult{CorrectChars: 100, IncorrectChars: 0, DurationMs: 0}, 0.9)
	if s.WPM != 0 || s.Score != 0 {
		t.Errorf("zero duration => WPM/Score should be 0, got %+v", s)
	}
}

func TestAggregateBest(t *testing.T) {
	agg, acc, q := Aggregate([]float64{40, 65, 55}, []float64{0.95, 0.97, 0.96}, Best, 1)
	if !almost(agg, 65) {
		t.Errorf("best agg = %v, want 65", agg)
	}
	if !q {
		t.Error("best should qualify with >=1 attempt")
	}
	if !almost(acc, 0.96) {
		t.Errorf("aggAccuracy = %v, want ~0.96", acc)
	}
}

func TestAggregateAverageQualifies(t *testing.T) {
	agg, _, q := Aggregate([]float64{40, 50, 60}, []float64{0.9, 0.9, 0.9}, Average, 3)
	if !almost(agg, 50) {
		t.Errorf("average agg = %v, want 50", agg)
	}
	if !q {
		t.Error("average should qualify when committed >= minAttemptsToQualify")
	}
}

func TestAggregateAveragePartialDoesNotQualify(t *testing.T) {
	// Only 2 committed but need 3 to qualify.
	agg, _, q := Aggregate([]float64{40, 50}, []float64{0.9, 0.9}, Average, 3)
	if q {
		t.Error("partial average set should not qualify")
	}
	// agg is still computed (for display) but qualified=false keeps it off the board.
	if !almost(agg, 45) {
		t.Errorf("average agg = %v, want 45", agg)
	}
}

func TestAggregateEmpty(t *testing.T) {
	agg, acc, q := Aggregate(nil, nil, Best, 1)
	if agg != 0 || acc != 0 || q {
		t.Errorf("empty aggregate = (%v,%v,%v), want (0,0,false)", agg, acc, q)
	}
}
