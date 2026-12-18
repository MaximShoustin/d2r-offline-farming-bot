package input

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ClickAt performs one client-relative plain click under the gameplay lease.
// It refreshes geometry and rejects focus or size changes before sending input.
func (c *Controller) ClickAt(clientX, clientY int, button MouseButton) error {
	return c.positionedClick(context.Background(), clientX, clientY, nil, button, 0)
}

// ClickAtAfterMove waits for the game to process the cursor move before clicking.
// Cancellation, focus loss, or changed client geometry during the wait blocks the click.
func (c *Controller) ClickAtAfterMove(ctx context.Context, clientX, clientY int, button MouseButton, settle time.Duration) error {
	return c.positionedClick(ctx, clientX, clientY, nil, button, settle)
}

// ClickAtWithCtrlShift moves and performs exactly one Ctrl+Shift click under
// one gameplay lease. Both modifiers and the mouse button are released on every
// partial failure. Any release failure stops subsequent gameplay input.
func (c *Controller) ClickAtWithCtrlShift(clientX, clientY int, button MouseButton) error {
	return c.positionedClick(context.Background(), clientX, clientY, []Key{"ctrl", "shift"}, button, 0)
}

func (c *Controller) positionedClick(ctx context.Context, clientX, clientY int, modifiers []Key, button MouseButton, settle time.Duration) error {
	if !isValidMouseButton(button) {
		return fmt.Errorf("positioned click: %w", ErrInvalidMouseButton)
	}
	return c.withGameplayAction(func() error { return c.sendPositionedClick(ctx, clientX, clientY, modifiers, button, settle) })
}

func (c *Controller) sendPositionedClick(ctx context.Context, clientX, clientY int, modifiers []Key, button MouseButton, settle time.Duration) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	win, bound := c.window, c.bound
	c.mu.Unlock()
	if !bound {
		return fmt.Errorf("positioned click: %w", ErrWindowNotBound)
	}
	fresh, err := c.api.ClientArea(nativeWindow(win.Handle))
	if err != nil {
		return fmt.Errorf("refresh positioned click window: %w", err)
	}
	// Fixed UI coordinates were gated against the bound size. A resize between
	// the caller's check and this lease must not turn them into clamped clicks.
	if fresh.Handle != win.Handle || fresh.ClientWidth <= 0 || fresh.ClientHeight <= 0 || fresh.ClientWidth != win.ClientWidth || fresh.ClientHeight != win.ClientHeight {
		return fmt.Errorf("positioned click geometry changed: %w", ErrInvalidClientArea)
	}
	pt := clientToScreenPoint(fresh, clientX, clientY)
	attrs := []any{"modifiers", modifiers, "button", button, "client_x", pt.clientX, "client_y", pt.clientY, "screen_x", pt.screenX, "screen_y", pt.screenY, "clamped", pt.clamped}
	if err = c.actionGuard("mouse", "positioned_click", "mouse_positioned_click", attrs...); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			c.logInputAction("mouse", "positioned_click", "mouse_positioned_click", false, "transaction", err, attrs...)
		} else {
			c.logAllowedAction("mouse", "positioned_click", "mouse_positioned_click", attrs...)
		}
	}()
	if !c.api.IsForeground(nativeWindow(win.Handle)) {
		return fmt.Errorf("positioned click: %w", ErrWindowNotForeground)
	}
	if c.ModifierHoldActive() {
		return fmt.Errorf("positioned click: held gameplay input active")
	}
	c.keyMu.Lock()
	c.mouseMu.Lock()
	stopAfterRelease := false
	defer func() {
		c.mouseMu.Unlock()
		c.keyMu.Unlock()
		// Stop may release a held gameplay action and acquire these locks itself.
		if stopAfterRelease {
			c.Stop("positioned_click_release_failed")
		}
	}()
	keysAttempted := make([]Key, 0, len(modifiers))
	mouseAttempted := false
	defer func() {
		if mouseAttempted {
			if releaseErr := c.mouse.ButtonUp(button); releaseErr != nil {
				stopAfterRelease = true
				err = errors.Join(err, fmt.Errorf("positioned click mouse cleanup: %w", releaseErr))
			}
		}
		for i := len(keysAttempted) - 1; i >= 0; i-- {
			if releaseErr := c.keys.KeyUp(keysAttempted[i]); releaseErr != nil {
				stopAfterRelease = true
				err = errors.Join(err, fmt.Errorf("positioned click %s cleanup: %w", keysAttempted[i], releaseErr))
				if retryErr := c.keys.KeyUp(keysAttempted[i]); retryErr != nil {
					err = errors.Join(err, fmt.Errorf("positioned click %s cleanup retry: %w", keysAttempted[i], retryErr))
				}
			}
		}
	}()
	if err = c.mouse.MoveTo(pt.screenX, pt.screenY); err != nil {
		return fmt.Errorf("positioned click move: %w", err)
	}
	if settle > 0 {
		timer := time.NewTimer(settle)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
		afterMove, err := c.api.ClientArea(nativeWindow(win.Handle))
		if err != nil {
			return fmt.Errorf("refresh positioned click window after cursor move: %w", err)
		}
		if afterMove.Handle != fresh.Handle || afterMove.ClientLeft != fresh.ClientLeft || afterMove.ClientTop != fresh.ClientTop ||
			afterMove.ClientWidth != fresh.ClientWidth || afterMove.ClientHeight != fresh.ClientHeight {
			return fmt.Errorf("positioned click geometry changed after cursor move: %w", ErrInvalidClientArea)
		}
	}
	for _, key := range modifiers {
		// A failed sender may have delivered part of the OS transaction. Release
		// every attempted key, including the one whose KeyDown returned an error.
		keysAttempted = append(keysAttempted, key)
		if err = c.keys.KeyDown(key); err != nil {
			return fmt.Errorf("positioned click %s down: %w", key, err)
		}
	}
	if len(modifiers) > 0 {
		time.Sleep(modifierClickHold)
	}
	if err = c.actionGuard("mouse", "positioned_click", "mouse_positioned_click", attrs...); err != nil {
		return err
	}
	if !c.api.IsForeground(nativeWindow(win.Handle)) {
		return fmt.Errorf("positioned click before button: %w", ErrWindowNotForeground)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	mouseAttempted = true
	if err = c.mouse.ButtonDown(button); err != nil {
		return fmt.Errorf("positioned click button down: %w", err)
	}
	if err = c.mouse.ButtonUp(button); err != nil {
		stopAfterRelease = true
		return fmt.Errorf("positioned click button up: %w", err)
	}
	mouseAttempted = false
	if len(modifiers) > 0 {
		time.Sleep(modifierClickHold)
	}
	return nil
}
