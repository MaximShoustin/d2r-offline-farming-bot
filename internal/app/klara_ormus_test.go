package app

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Tyniann/d2r-offline-farming-bot/internal/memory"
)

func TestKlaraNeedsTownHeal(t *testing.T) {
	for _, tc := range []struct {
		life, maximum, stated uint32
		want                  bool
	}{
		{783, 783, 740, true},
		{646, 740, 740, true},
		{740, 740, 740, true},
		{820, 820, 740, false},
		{820, 850, 850, true},
	} {
		snap := memory.Snapshot{HP: tc.life, MaxHP: tc.maximum, StatedMaxHP: tc.stated}
		if got := klaraNeedsTownHeal(snap); got != tc.want {
			t.Errorf("life %d/%d with stated max %d: needs heal = %t, want %t", tc.life, tc.maximum, tc.stated, got, tc.want)
		}
	}
}

func TestKlaraOrmusIDMatchesCASC(t *testing.T) {
	// The fixture projects Id and *hcIdx from the local 3.4.95032 monstats.txt.
	data, err := os.ReadFile("testdata/ormus-monstats.tsv")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("Id\t*hcIdx\normus\t%d", memory.DiagnosticOrmusNPCID)
	if got := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")); got != want {
		t.Fatalf("Ormus CASC row = %q, want %q", got, want)
	}
}
