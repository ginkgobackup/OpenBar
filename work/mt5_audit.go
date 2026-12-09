package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"candle/mt5trade"
)

// A trade log is the one thing this program keeps that a broker's own history
// cannot replace: what the panel meant to send, to which login, and what came
// back. The terminal shows the deals that happened; it does not show the order
// that was refused for margin, the one that timed out with an unknown outcome,
// or the close that a reduce line fired at three in the morning. Real money
// passes through here, so every write is written down.
//
// The file is JSONL beside the settings: one object per line, append-only, so
// a half-written last line costs that line and not the file.

// tradeLogPath is the log's file, "" when this computer has no config
// directory to keep it in.
func tradeLogPath() string {
	s := settingsPath()
	if s == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s), "trades.jsonl")
}

// tradeLogEntry is one write as the log holds it. The keys are English and
// fixed: this file is read by a script or a spreadsheet, never by a person
// who needs it to be pretty, and a key that changes with a translation is a
// column that changes with a translation.
type tradeLogEntry struct {
	At        string  `json:"at"`
	Terminal  string  `json:"terminal"`
	Login     int64   `json:"login"`
	Server    string  `json:"server"`
	Live      bool    `json:"live"`
	Op        string  `json:"op"`
	Symbol    string  `json:"symbol"`
	Volume    float64 `json:"volume"`
	Price     float64 `json:"price"`
	SL        float64 `json:"sl"`
	TP        float64 `json:"tp"`
	Deviation int     `json:"deviation"`
	Position  int64   `json:"position"`
	Order     int64   `json:"order"`
	Comment   string  `json:"comment"`
	Retcode   uint32  `json:"retcode"`
	Deal      int64   `json:"deal"`
	Ticket    int64   `json:"ticket"`
	Filled    float64 `json:"filled"`
	Fill      float64 `json:"fill"`
	Err       string  `json:"err"`
	Ms        int64   `json:"ms"`
}

// mt5LogWrite is the client's audit hook: every answered write, in the order
// it was answered.
func mt5LogWrite(w mt5trade.Write) { appendTradeLog(tradeLogPath(), w) }

// logTrade refuses to lose a line to a bad moment: a full disk, a locked file
// or a directory that is not there costs the line, and never the trade.
func appendTradeLog(path string, w mt5trade.Write) {
	if path == "" {
		return
	}
	at := w.At
	if at.IsZero() {
		at = time.Now()
	}
	line, err := json.Marshal(tradeLogEntry{
		At: at.Format(time.RFC3339Nano), Terminal: w.Terminal,
		Login: w.Login, Server: w.Server, Live: !w.Demo,
		Op: w.Op, Symbol: w.Symbol, Volume: w.Volume, Price: w.Price,
		SL: w.SL, TP: w.TP, Deviation: w.Deviation,
		Position: w.Position, Order: w.Order, Comment: w.Comment,
		Retcode: w.Retcode, Deal: w.Deal, Ticket: w.Ticket,
		Filled: w.Filled, Fill: w.Fill, Err: w.Err,
		Ms: w.Took.Milliseconds(),
	})
	if err != nil {
		return
	}
	tradeLogMu.Lock()
	defer tradeLogMu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}

var tradeLogMu sync.Mutex
