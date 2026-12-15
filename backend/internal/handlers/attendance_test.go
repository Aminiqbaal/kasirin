package handlers

import "testing"

func TestDistance(t *testing.T) {
	if d := distance(0, 0, 0, 1); d < 111000 || d > 111400 {
		t.Fatalf("1 derajat bujur di ekuator = %.0f m", d)
	}
	if d := distance(-7.25, 112.75, -7.25, 112.75); d != 0 {
		t.Fatalf("titik sama = %.0f m", d)
	}
}
