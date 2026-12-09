//go:build !windows || !amd64

package mt5trade

import (
	"context"
)

// Client would trade through a MetaTrader 5 terminal, which only Windows
// has: elsewhere it is the shape the application compiles against.
type Client struct {
	Terminal string
	DemoOnly bool
	Login    int64
	Live     map[string]bool

	// Audit is the shape the application sets on every platform; nothing is
	// ever written here, so it is never called.
	Audit AuditFunc
}

// AllowLive would name the real accounts a client may write to. Nothing is
// written here at all, so it only keeps the shape the same.
func (c *Client) AllowLive(map[string]bool) *Client { return c }

// WithAudit keeps the shape of the Windows client. No write ever reaches it.
func (c *Client) WithAudit(f AuditFunc) *Client { c.Audit = f; return c }

// ErrUnsupported is why there is no trading here.
var ErrUnsupported = Errf(CodeUnsupported, nil)

// New makes a client that says why it cannot trade.
func New(string) *Client { return &Client{} }

// ForLogin makes one that would refuse every other account.
func ForLogin(_ string, _ int64) *Client { return &Client{} }

// Disconnect is nothing here.
func (c *Client) Disconnect() {}

func (c *Client) Spec(context.Context, string) (Spec, error) { return Spec{}, ErrUnsupported }

func (c *Client) Account(context.Context) (Account, error) { return Account{}, ErrUnsupported }

func (c *Client) Positions(context.Context, string) ([]Position, error) { return nil, ErrUnsupported }

func (c *Client) Send(context.Context, Request) (Result, error) { return Result{}, ErrUnsupported }

func (c *Client) Orders(context.Context, string) ([]Order, error) { return nil, ErrUnsupported }

func (c *Client) Check(context.Context, Request) (*CheckResult, error) {
	return nil, ErrUnsupported
}

func (c *Client) Close(context.Context, Position, int) (Result, error) {
	return Result{}, ErrUnsupported
}

func (c *Client) ClosePart(context.Context, Position, float64, int) (Result, error) {
	return Result{}, ErrUnsupported
}

func (c *Client) DeleteOrder(context.Context, Order) (Result, error) {
	return Result{}, ErrUnsupported
}

func (c *Client) ModifyOrder(context.Context, Order, float64, float64, float64) (Result, error) {
	return Result{}, ErrUnsupported
}

func (c *Client) SetStops(context.Context, Position, float64, float64) (Result, error) {
	return Result{}, ErrUnsupported
}
