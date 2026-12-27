package memory

const (
	diagnosticDifficultyPrimary340 = 0x1D68268
	diagnosticDifficultyMirror340  = 0x1D67948
)

// DiagnosticOrmusNPCID is the local D2R 3.4.95032 monstats.txt value for Id=ormus, column *hcIdx.
const DiagnosticOrmusNPCID uint32 = 255

// readDiagnosticDifficulty requires agreement between the two bytes observed
// across all three difficulties on 3.4.95032. The caller supplies an in-game
// snapshot; the bytes can retain their previous value at the difficulty menu.
func (p *ProbeReader) readDiagnosticDifficulty(moduleBase uintptr, identity *IdentityProbe) {
	primary, primaryErr := p.reader.ReadUint8(moduleBase + diagnosticDifficultyPrimary340)
	mirror, mirrorErr := p.reader.ReadUint8(moduleBase + diagnosticDifficultyMirror340)
	if primaryErr != nil || mirrorErr != nil || primary > 2 || primary != mirror {
		identity.Reason = "difficulty_unverified"
		return
	}
	identity.Difficulty = primary
	identity.DifficultyOK = true
	identity.Reason = ""
}

// SupportsGameFeedProbe reports whether a build has a separate diagnostic profile.
func SupportsGameFeedProbe(version string) bool {
	return version == "3.4.95032"
}

// NewGameFeedProbe creates a snapshot reader for a locally verified diagnostic
// build. Callers must keep these offsets out of the gameplay compatibility gate.
// It returns nil when the detected executable version has no diagnostic profile.
func NewGameFeedProbe(reader *Reader, detectedVersion string) *ProbeReader {
	if !SupportsGameFeedProbe(detectedVersion) {
		return nil
	}

	// The live UI signature resolved the UI RVA. The unit table was located by
	// matching player and entity buckets and validating the result in offline
	// town with readable position, vitals, and item records.
	offsets := DefaultOffsetSet()
	offsets.D2RVersion = detectedVersion
	offsets.UnitTable = 0x1EBE5F0
	offsets.UI = 0x1ECE2EC
	// These older module-relative addresses were not validated for this build.
	offsets.GameData = 0
	offsets.Expansion = 0
	// The live hover signature resolved this address. The active flag set
	// over Lower Kurast chest 147 and cleared after the cursor moved away.
	offsets.Hover = 0x1E12220
	probe := NewProbeReader(reader, offsets)
	probe.fixedDiagnosticOffsets = true
	return probe
}

// NewTeleportTrialProbe uses the verified diagnostic offsets with the normal
// reader's offset resolution for the isolated teleport trial. It does not
// register the build for production gameplay.
func NewTeleportTrialProbe(reader *Reader, detectedVersion string) *ProbeReader {
	probe := NewGameFeedProbe(reader, detectedVersion)
	if probe != nil {
		probe.fixedDiagnosticOffsets = false
	}
	return probe
}
