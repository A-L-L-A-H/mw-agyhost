//go:build !windows

package notify

import "context"

// NewNotifier returns a no-op notifier on platforms without a toast backend.
// The caller still receives a non-nil Notifier, so the daemon code path is
// identical everywhere.
func NewNotifier(cfg Config) Notifier {
	return &noopNotifier{}
}

// noopNotifier reports that toasts are unsupported on this platform.
type noopNotifier struct{}

func (n *noopNotifier) Send(ctx context.Context, title, message string) error {
	return ErrToastUnsupported
}

// disabledNotifier refuses every toast without touching platform APIs.
type disabledNotifier struct{}

func (d *disabledNotifier) Send(ctx context.Context, title, message string) error {
	return ErrToastDisabled
}
