package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/mt5trade"
)

// The keys of the order toolbar ask before they send, whatever the panel's
// own switch says: a key is easier to hit than a button, so it costs a
// dialog and not a position.
func TestMT5KeysAskBeforeSendingTheTypedOrder(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.Confirm = false // the panel's own switch is off; a key still asks
	press(tt, ui.Cmd, ui.KeyB)
	if s.Pending == nil || s.Pending.Request.Side != mt5trade.Buy {
		t.Fatalf("Ctrl+B did not ask about a buy: %+v", s.Pending)
	}
	if s.Writing {
		t.Fatal("Ctrl+B sent the order without asking")
	}
	s.Pending = nil
	press(tt, ui.Cmd, ui.KeyS)
	if s.Pending == nil || s.Pending.Request.Side != mt5trade.Sell {
		t.Fatalf("Ctrl+S did not ask about a sell: %+v", s.Pending)
	}
	if s.Writing {
		t.Fatal("Ctrl+S sent the order without asking")
	}
}

// A confirmation already on screen is not replaced by a second key: what it
// asks about is what was read.
func TestMT5KeysLeaveAConfirmationAlone(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	press(tt, ui.Cmd, ui.KeyB)
	first := s.Pending
	if first == nil {
		t.Fatal("Ctrl+B did not ask about a buy")
	}
	press(tt, ui.Cmd, ui.KeyS)
	if s.Pending != first {
		t.Fatalf("a second key replaced the confirmation: %+v", s.Pending)
	}
}

// Ctrl+L puts the pair of lines down and takes it away again; it sends
// nothing, so it acts at once.
func TestMT5KeyTogglesTheLines(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	press(tt, ui.Cmd, ui.KeyL)
	if s.Line == nil {
		t.Fatal("Ctrl+L did not put the lines on the chart")
	}
	if s.Pending != nil || s.Writing {
		t.Fatal("putting the lines down sent something")
	}
	press(tt, ui.Cmd, ui.KeyL)
	if s.Line != nil {
		t.Fatal("Ctrl+L did not take the lines away")
	}
}

// With the lines drawn the side is the stop's, so Ctrl+B and Ctrl+S do
// nothing and Ctrl+Enter sends what the pair stands for — once the pair is
// the trader's: still following the pointer, or a line still carried, it is
// not yet the price meant.
func TestMT5KeySendsTheDrawnOrderOnlyWhenItIsPlaced(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	press(tt, ui.Cmd, ui.KeyL)
	if s.Line == nil {
		t.Fatal("Ctrl+L did not put the lines on the chart")
	}
	// Still following the pointer.
	press(tt, ui.Cmd, ui.KeyEnter)
	if s.Pending != nil {
		t.Fatalf("a pair still following the pointer was sent: %+v", s.Pending)
	}
	if s.Message != lang.T("先在图表上点击一下，把两条线落定") {
		t.Fatalf("the chart did not say what is missing: %q", s.Message)
	}
	// The side is the stop's: the typed keys are not an order here.
	s.Message = ""
	press(tt, ui.Cmd, ui.KeyB)
	if s.Pending != nil {
		t.Fatalf("Ctrl+B sent an order while the lines stood for one: %+v", s.Pending)
	}
	// Placed, and nothing carried.
	s.Line.Placing = false
	s.Message = ""
	press(tt, ui.Cmd, ui.KeyEnter)
	if s.Pending == nil {
		t.Fatal("Ctrl+Enter did not ask about the drawn order")
	}
	if s.Writing {
		t.Fatal("Ctrl+Enter sent the drawn order without asking")
	}
}

// The keys are the toolbar's: off an MT5 chart, or with a dialog open, they
// do nothing at all.
func TestMT5KeysAreTheToolbarsOwn(t *testing.T) {
	a, tt := mt5TestOpen(t)
	s := a.mt5View()
	s.On = false
	press(tt, ui.Cmd, ui.KeyB)
	if s.Pending != nil {
		t.Fatalf("Ctrl+B asked about an order with the toolbar shut: %+v", s.Pending)
	}
	s.On = true
	a.dialog = true
	press(tt, ui.Cmd, ui.KeyB)
	if s.Pending != nil {
		t.Fatalf("Ctrl+B asked about an order behind a dialog: %+v", s.Pending)
	}
}

// A button's tooltip ends with the key that does what it does, so that the
// keys can be found without being told: beside the words it already has, or
// alone where it had none.
func TestMT5ButtonsNameTheirKeys(t *testing.T) {
	if got := mt5KeyTip("", "B"); got != cmdKey+"B" {
		t.Fatalf("a key with nothing to say reads %q", got)
	}
	if got := mt5KeyTip("x", "S"); got != "x · "+cmdKey+"S" {
		t.Fatalf("a key beside a tip reads %q", got)
	}
}
