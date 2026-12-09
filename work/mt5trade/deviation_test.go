package mt5trade

import "testing"

// A point is not a pip everywhere: on an index quoted to 0.01, twenty points
// is a fifth of one index point, which is no tolerance at all. The default has
// to come from the market's own spread, not from a constant that only fits
// the markets it was measured on.
func TestSlippageFollowsTheSpreadOfTheMarket(t *testing.T) {
	for _, c := range []struct {
		why  string
		spec Spec
		want int
	}{
		{"a pip market keeps the floor", Spec{Point: 0.0001, SpreadPoints: 2}, DefaultDeviation},
		{"an index gets three spreads", Spec{Point: 0.01, SpreadPoints: 120}, 360},
		{"no spread reported keeps the floor", Spec{Point: 0.01}, DefaultDeviation},
		{"a spread under the floor keeps the floor", Spec{Point: 0.0001, SpreadPoints: 5}, DefaultDeviation},
	} {
		if got := DeviationFor(c.spec); got != c.want {
			t.Errorf("%s: got %d points, want %d", c.why, got, c.want)
		}
	}
}

// A check answers 0 for a request it would take; a send answers 10009. Both
// mean "yes", and a panel that only knew the send's dialect would read every
// good check as a refusal and hold back every order it ever sent.
func TestACheckSaysYesWithNought(t *testing.T) {
	for _, c := range []struct {
		code uint32
		want bool
	}{
		{0, true},
		{RetcodePlaced, true},
		{RetcodeDone, true},
		{10019, false},
		{10014, false},
		{10029, false},
	} {
		r := &CheckResult{Retcode: c.code}
		if got := r.OK(); got != c.want {
			t.Errorf("retcode %d: OK = %v, want %v", c.code, got, c.want)
		}
	}
}

// The freeze distance is the band around the quote where the market takes no
// trade operation at all: a stop set inside it is not "tight", it is a change
// the server refuses with a bare 10029 while the terminal draws nothing.
func TestAStopInsideTheFreezeDistanceIsNamedBeforeTheServerRefusesIt(t *testing.T) {
	sp := Spec{Point: 0.01, FreezeLevel: 30, Bid: 2000, Ask: 2000.2}
	if err := sp.Frozen(sp.Bid, 2000.15); err == nil {
		t.Fatal("a stop 15 points from the quote was not seen as frozen")
	} else if e, ok := err.(*Error); !ok || e.Code != CodeFrozen {
		t.Fatalf("frozen stop: got %v, want a %s", err, CodeFrozen)
	} else if len(e.Args) != 2 || e.Args[0] != "30" || e.Args[1] != "15" {
		t.Fatalf("the refusal does not carry the distance and the band: %v", e.Args)
	}
	if err := sp.Frozen(sp.Bid, 2001); err != nil {
		t.Errorf("a stop 100 points out is not frozen: %v", err)
	}
	if err := sp.Frozen(sp.Bid, 0); err != nil {
		t.Errorf("taking a stop away is never frozen: %v", err)
	}
	if err := (Spec{Point: 0.01, Bid: 2000}).Frozen(sp.Bid, 2000.05); err != nil {
		t.Errorf("a market with no freeze distance freezes nothing: %v", err)
	}
}
