//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_Rotation_CampaignsWork: an activity of type 0 has no page to ask
// for anything: the game marks something while it is open and what it does is
// all the server's. Every one a rotation opens is either done here or known to
// be nothing, or the game announces what never comes.
func TestLocal_Rotation_CampaignsWork(t *testing.T) {
	known := map[uint32]string{
		coreDataCampaign: "three times the Core Data of Hard Mode (bossloot.go)",
		7000:             "the Campaign Drop Support Plan (dropsupport.go)",
		40:               "The Fool's Scales: no script nor table of the client names it",
		50669:            "Black Friday 2026: idem",
		50670:            "Black Friday 2026: idem",
		30724:            "the UR exchange's page, always open: its claims are missions",
	}
	if len(dropSupportStages()) == 0 {
		t.Error("no stage raised by any campaign")
	}
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			for _, config := range openActivities(time.Now()) {
				if config.Type == 0 && known[config.ID] == "" {
					t.Errorf("activity %d, of type 0, is open and nothing says what it does", config.ID)
				}
			}
		})
	}
}
