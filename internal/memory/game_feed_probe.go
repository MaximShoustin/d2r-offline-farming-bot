package memory

// NewGameFeedProbe creates a snapshot reader for a locally verified diagnostic
// build. Callers must keep these offsets out of the gameplay compatibility gate.
// It returns nil when the detected executable version has no diagnostic profile.
func NewGameFeedProbe(reader *Reader, detectedVersion string) *ProbeReader {
	if detectedVersion != "3.4.95032" {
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
	offsets.Hover = 0
	probe := NewProbeReader(reader, offsets)
	probe.fixedDiagnosticOffsets = true
	return probe
}
