package ipc

import (
	"context"

	"github.com/Pranjal-SB/lazyaria/internal/daemon"
)

type CaptureTokenParams struct {
	Token string `json:"token"`
}

type CaptureTokensParams struct {
	Tokens []string `json:"tokens"`
}

type CaptureItemResult struct {
	Item daemon.CaptureItem `json:"item"`
}

type CaptureItemsResult struct {
	Items []daemon.CaptureItem `json:"items"`
}

// CaptureAdd sends a captured download. It is never sent twice: it is not
// read-only, so a hang-up fails it with ErrCutOff.
func (c *Client) CaptureAdd(ctx context.Context, p daemon.CaptureParams) (daemon.CaptureResult, error) {
	var r daemon.CaptureResult
	err := c.call(ctx, "capture.add", p, &r)
	return r, err
}

func (c *Client) CaptureStart(ctx context.Context, token string) (daemon.CaptureItem, error) {
	var r CaptureItemResult
	err := c.call(ctx, "capture.start", CaptureTokenParams{Token: token}, &r)
	return r.Item, err
}

func (c *Client) CaptureUndo(ctx context.Context, token string) error {
	return c.call(ctx, "capture.undo", CaptureTokenParams{Token: token}, nil)
}

func (c *Client) CaptureStatus(ctx context.Context, tokens []string) ([]daemon.CaptureItem, error) {
	var r CaptureItemsResult
	err := c.call(ctx, "capture.status", CaptureTokensParams{Tokens: tokens}, &r)
	return r.Items, err
}
