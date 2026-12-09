package mt5trade

import "testing"

// A part-filled order is a fill, not a refusal. The distinction decides
// whether a caller reports a trade that happened, and whether a close that
// took half a position is retried against a size that no longer exists.
func TestAPartFillIsAFillAndNotARefusal(t *testing.T) {
	for _, c := range []struct {
		retcode uint32
		ok      bool
		partial bool
		why     string
	}{
		{RetcodeDone, true, false, "a finished deal"},
		{RetcodePlaced, true, false, "an order accepted"},
		{RetcodePartial, false, true, "part of the size filled"},
		{10015, false, false, "an invalid size"},
		{10030, false, false, "unsupported filling"},
		{10004, false, false, "a requote"},
	} {
		r := Result{Retcode: c.retcode}
		if r.OK() != c.ok {
			t.Errorf("%s (%d): OK = %v, want %v", c.why, c.retcode, r.OK(), c.ok)
		}
		if r.Partial() != c.partial {
			t.Errorf("%s (%d): Partial = %v, want %v", c.why, c.retcode, r.Partial(), c.partial)
		}
	}
}

// A part fill is neither a plain success nor a plain failure, so it must not
// be read as either: OK stays false, which keeps every "did it all go
// through" question honest, and Partial says what did happen.
func TestAPartFillIsNotTheWholeOrder(t *testing.T) {
	r := Result{Retcode: RetcodePartial, Volume: 0.6}
	if r.OK() {
		t.Fatal("a part fill was reported as a whole one")
	}
	if !r.Partial() {
		t.Fatal("a part fill was not reported as one")
	}
}

// What a result says it took, and whether that was part of the size asked.
// The retcode decides the second, and only the second: a DONE that echoes a
// volume of nought is a whole fill, because the volume of a result is not the
// volume that moved, and a caller that read it as "nothing closed" would say
// so to a trader whose position is gone.
func TestFilledReadsTheRetcodeBeforeTheVolume(t *testing.T) {
	for _, c := range []struct {
		retcode uint32
		volume  float64
		asked   float64
		got     float64
		part    bool
		why     string
	}{
		{RetcodeDone, 0.10, 0.10, 0.10, false, "a finished deal, with its size"},
		{RetcodeDone, 0, 0.10, 0.10, false, "a finished deal that echoed no size"},
		{RetcodePlaced, 0, 0.10, 0.10, false, "an order accepted"},
		{RetcodePartial, 0.04, 0.10, 0.04, true, "part of the size filled"},
		{RetcodePartial, 0, 0.10, 0, true, "a part fill that took nothing"},
		{RetcodePartial, 0.10, 0.10, 0.10, false, "a part fill of the whole"},
		{RetcodePartial, 0.30, 0.10, 0.10, false, "a part fill larger than the ask"},
	} {
		got, part := Result{Retcode: c.retcode, Volume: c.volume}.Filled(c.asked)
		if got != c.got || part != c.part {
			t.Errorf("%s (%d, volume %v of %v): Filled = %v, %v, want %v, %v",
				c.why, c.retcode, c.volume, c.asked, got, part, c.got, c.part)
		}
	}
}
