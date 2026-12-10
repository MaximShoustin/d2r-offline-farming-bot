package input

// ObserveOutput reports OS input attempts from this controller after the sender returns.
// Configure it before binding the controller to a window.
func (c *Controller) ObserveOutput(report func(action string, data map[string]any, err error)) {
	keys := observedKeys{KeySender: c.keys, report: report}
	if runes, ok := c.keys.(runeSender); ok {
		c.keys = observedRunes{observedKeys: keys, runes: runes}
	} else {
		c.keys = keys
	}
	c.mouse = observedMouse{MouseSender: c.mouse, report: report}
}

type observedKeys struct {
	KeySender
	report func(string, map[string]any, error)
}

func (s observedKeys) KeyDown(key Key) error {
	err := s.KeySender.KeyDown(key)
	s.report("key_down", map[string]any{"key": key}, err)
	return err
}

func (s observedKeys) KeyUp(key Key) error {
	err := s.KeySender.KeyUp(key)
	s.report("key_up", map[string]any{"key": key}, err)
	return err
}

type observedRunes struct {
	observedKeys
	runes runeSender
}

func (s observedRunes) TypeRune(r rune) error {
	err := s.runes.TypeRune(r)
	s.report("type_character", map[string]any{"character": string(r)}, err)
	return err
}

type observedMouse struct {
	MouseSender
	report func(string, map[string]any, error)
}

func (s observedMouse) MoveTo(x, y int) error {
	err := s.MouseSender.MoveTo(x, y)
	s.report("mouse_move", map[string]any{"screen_x": x, "screen_y": y}, err)
	return err
}

func (s observedMouse) ButtonDown(button MouseButton) error {
	err := s.MouseSender.ButtonDown(button)
	s.report("mouse_down", map[string]any{"button": button}, err)
	return err
}

func (s observedMouse) ButtonUp(button MouseButton) error {
	err := s.MouseSender.ButtonUp(button)
	s.report("mouse_up", map[string]any{"button": button}, err)
	return err
}
