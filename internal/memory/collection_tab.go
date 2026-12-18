package memory

import (
	"encoding/binary"
	"fmt"
)

// Gate 25.4, D2R 3.2.92777: runtime code at RVA 0x1EC7D1 reads the
// PanelManager global; BankExpansionLayout's initializer assigns the named
// material groups. Captured objects and provenance live in testdata/collection-tabs.json.
// These are UI structure offsets, not item IDs. No heap scan or screenshot
// interpretation participates in a gameplay snapshot.
const (
	collectionPanelManagerRVA = 0x1EF1758
	collectionStashVTableRVA  = 0x171C138
	collectionWidgetParentAt  = 0x30
	collectionWidgetStateAt   = 0x50
	collectionWidgetListAt    = 0x58
	collectionWidgetLengthAt  = 0x60
)

type collectionTabEvidence struct {
	manager, stash uintptr
	groups         [4]uintptr
	tab            string
}

func (p *ProbeReader) readCollectionTab(moduleBase uintptr) (collectionTabEvidence, error) {
	manager, err := p.reader.ReadUint64(moduleBase + collectionPanelManagerRVA)
	if err != nil || manager == 0 {
		return collectionTabEvidence{}, fmt.Errorf("collection panel manager unavailable")
	}
	return p.readCollectionTabFromManager(manager, moduleBase+collectionStashVTableRVA)
}

func (p *ProbeReader) readCollectionTabFromManager(manager uint64, expectedVTable uintptr) (collectionTabEvidence, error) {
	panel, err := p.reader.ReadBytes(uintptr(manager), 0x80)
	if err != nil || !p.collectionWidgetNamed(panel, "PanelManager") {
		return collectionTabEvidence{}, fmt.Errorf("collection panel manager invalid")
	}
	length := binary.LittleEndian.Uint64(panel[collectionWidgetLengthAt:])
	list := binary.LittleEndian.Uint64(panel[collectionWidgetListAt:])
	if length == 0 || length > 64 || list == 0 {
		return collectionTabEvidence{}, fmt.Errorf("collection panel list unavailable")
	}
	children, err := p.reader.ReadBytes(uintptr(list), int(length)*8)
	if err != nil {
		return collectionTabEvidence{}, fmt.Errorf("collection panel list: %w", err)
	}
	var stash uintptr
	for i := 0; i < len(children); i += 8 {
		child := uintptr(binary.LittleEndian.Uint64(children[i:]))
		if child == 0 {
			return collectionTabEvidence{}, fmt.Errorf("collection panel child unavailable")
		}
		var matches bool
		if expectedVTable == 0 {
			data, e := p.reader.ReadBytes(child, 0x20)
			matches = e == nil && p.collectionWidgetNamed(data, "BankExpansionLayout")
		} else {
			vtable, e := p.reader.ReadUint64(child)
			if e != nil {
				return collectionTabEvidence{}, fmt.Errorf("collection panel child: %w", e)
			}
			matches = uintptr(vtable) == expectedVTable
		}
		if matches {
			if stash != 0 {
				return collectionTabEvidence{}, fmt.Errorf("collection stash widget ambiguous")
			}
			stash = child
		}
	}
	if stash == 0 {
		return collectionTabEvidence{}, fmt.Errorf("collection stash widget unavailable")
	}
	widget, err := p.reader.ReadBytes(stash, 0x2A0)
	if err != nil || !p.collectionWidgetNamed(widget, "BankExpansionLayout") || binary.LittleEndian.Uint64(widget[collectionWidgetParentAt:]) != manager || !collectionWidgetActive(widget) {
		return collectionTabEvidence{}, fmt.Errorf("collection stash widget invalid or inactive")
	}
	active := ""
	evidence := collectionTabEvidence{manager: uintptr(manager), stash: stash}
	for index, group := range []struct {
		offset    int
		name, tab string
	}{
		{0x278, "basicstash_container", "basic"},
		{0x288, "advancedstash_gems", "gems"},
		{0x290, "advancedstash_materials", "materials"},
		{0x298, "advancedstash_runes", "runes"},
	} {
		address := uintptr(binary.LittleEndian.Uint64(widget[group.offset:]))
		evidence.groups[index] = address
		if address == 0 {
			return collectionTabEvidence{}, fmt.Errorf("collection tab widget unavailable")
		}
		data, e := p.reader.ReadBytes(address, 0x80)
		if e != nil || !p.collectionWidgetNamed(data, group.name) || binary.LittleEndian.Uint64(data[collectionWidgetParentAt:]) != uint64(stash) || data[0x50] > 1 || data[0x51] > 1 || data[0x50] != data[0x51] {
			return collectionTabEvidence{}, fmt.Errorf("collection tab widget invalid")
		}
		if collectionWidgetActive(data) {
			if active != "" {
				return collectionTabEvidence{}, fmt.Errorf("collection tab ambiguous")
			}
			active = group.tab
		}
	}
	// Basic (Personal/Shared) and Materials are valid navigation starts. Retain
	// their evidence; ingredient actions still require confirmed Gems or Runes.
	if active == "" {
		return collectionTabEvidence{}, fmt.Errorf("collection stash tab inactive")
	}
	evidence.tab = active
	return evidence, nil
}

// InspectCollectionTab searches a bounded module region for the named stash
// widget tree. The result is diagnostic and cannot authorize input.
func (p *ProbeReader) InspectCollectionTab(snap Snapshot) (string, error) {
	return p.inspectCollectionTab(snap, false)
}

func (p *ProbeReader) inspectCollectionTab(snap Snapshot, resolveBasic bool) (string, error) {
	if !snap.Valid || snap.Phase != GamePhaseInGame || !snap.UI.StashOpen {
		return "", fmt.Errorf("collection tab inspection requires an open stash")
	}
	base := p.reader.access.ModuleBase()
	size := p.reader.access.ModuleSize()
	off := p.ensureOffsets(base)
	const radius = 0x80000
	if off.UI <= radius || off.UI >= uintptr(size) {
		return "", fmt.Errorf("collection tab inspection has no usable UI anchor")
	}
	low := (off.UI - radius) &^ 7
	high := min(off.UI+radius, uintptr(size))
	data, err := p.reader.readModuleImage(base+low, uint32(high-low))
	if err != nil {
		return "", err
	}
	seen := make(map[uint64]struct{})
	var match collectionTabEvidence
	for i := 0; i+8 <= len(data); i += 8 {
		manager := binary.LittleEndian.Uint64(data[i:])
		if manager < 0x10000 || manager >= 1<<47 || manager%8 != 0 ||
			(manager >= uint64(base) && manager < uint64(base)+uint64(size)) {
			continue
		}
		if _, checked := seen[manager]; checked {
			continue
		}
		seen[manager] = struct{}{}
		candidate, err := p.readCollectionTabFromManager(manager, 0)
		if err != nil {
			continue
		}
		if match.manager != 0 {
			return "", fmt.Errorf("collection tab inspection found multiple widget trees")
		}
		match = candidate
	}
	if match.manager == 0 {
		return "", fmt.Errorf("collection tab inspection found no validated widget tree")
	}
	again, err := p.readCollectionTabFromManager(uint64(match.manager), 0)
	if err != nil || again != match {
		return "", fmt.Errorf("collection tab changed during inspection")
	}
	if resolveBasic && match.tab == "basic" {
		tab, err := p.inspectBasicStashTab(match.groups[0])
		if err != nil {
			return "", err
		}
		confirmed, err := p.inspectBasicStashTab(match.groups[0])
		if err != nil || tab != confirmed {
			return "", fmt.Errorf("basic stash destination changed during inspection")
		}
		return tab, nil
	}
	return match.tab, nil
}

// InspectStashDestination distinguishes Personal from Shared in the diagnostic stash tree.
func (p *ProbeReader) InspectStashDestination(snap Snapshot) (string, error) {
	return p.inspectCollectionTab(snap, true)
}

func (p *ProbeReader) inspectBasicStashTab(widget uintptr) (string, error) {
	data, err := p.reader.ReadBytes(widget, 0x68)
	if err != nil || !collectionWidgetActive(data) {
		return "", fmt.Errorf("basic stash group unavailable")
	}
	count := binary.LittleEndian.Uint64(data[collectionWidgetLengthAt:])
	list := binary.LittleEndian.Uint64(data[collectionWidgetListAt:])
	if count == 0 || count > 64 || list == 0 {
		return "", fmt.Errorf("basic stash controls unavailable")
	}
	children, err := p.reader.ReadBytes(uintptr(list), int(count)*8)
	if err != nil {
		return "", fmt.Errorf("basic stash controls: %w", err)
	}
	tab := ""
	for i := 0; i < len(children); i += 8 {
		address := uintptr(binary.LittleEndian.Uint64(children[i:]))
		control, err := p.reader.ReadBytes(address, 0x52)
		if err != nil {
			return "", fmt.Errorf("basic stash control: %w", err)
		}
		if !p.collectionWidgetNamed(control, "SharedStashTabContainer") {
			continue
		}
		// The Shared navigation control is hidden on Personal and visible on Shared.
		if tab != "" || binary.LittleEndian.Uint64(control[collectionWidgetParentAt:]) != uint64(widget) ||
			control[0x50] > 1 || control[0x50] != control[0x51] {
			return "", fmt.Errorf("shared stash control invalid or ambiguous")
		}
		tab = "personal"
		if collectionWidgetActive(control) {
			tab = "shared"
		}
	}
	if tab == "" {
		return "", fmt.Errorf("shared stash control unavailable")
	}
	return tab, nil
}

func (p *ProbeReader) collectionWidgetNamed(data []byte, name string) bool {
	// Captured widget names are pointer/length/capacity strings, not item names.
	length := binary.LittleEndian.Uint64(data[0x10:])
	// PanelManager's captured short name marks inline storage in the high bit.
	capacity := binary.LittleEndian.Uint64(data[0x18:]) &^ (uint64(1) << 63)
	address := binary.LittleEndian.Uint64(data[0x08:])
	if length != uint64(len(name)) || capacity < length || capacity > 128 || address == 0 {
		return false
	}
	text, err := p.reader.ReadBytes(uintptr(address), len(name))
	return err == nil && string(text) == name
}

func collectionWidgetActive(data []byte) bool {
	// The setters at RVA 0x14F2F0 and 0x66FB60 assign visibility and activation.
	// Both must agree; half-switched panels do not authorize a click.
	return data[collectionWidgetStateAt] == 1 && data[collectionWidgetStateAt+1] == 1
}
