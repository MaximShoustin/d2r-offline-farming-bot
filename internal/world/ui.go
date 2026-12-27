package world

// UIState is the semantic read-only menu state used to gate fixed-coordinate actions.
type UIState struct {
	InventoryOpen bool
	// CharacterOpen is usable only when CharacterOpenKnown is true.
	CharacterOpen      bool
	CharacterOpenKnown bool
	NPCInteractOpen    bool
	NPCShopOpen        bool
	WaypointOpen       bool
	WaypointOpenKnown  bool
	StashOpen          bool
	QuitMenuOpen       bool
	CubeOpen           bool
	CubeOpenKnown      bool
}
