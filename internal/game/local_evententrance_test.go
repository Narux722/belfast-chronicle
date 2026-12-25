//go:build !core

package game

import (
	"strconv"
	"testing"
	"time"
)

// TestLocal_EventEntrance_Pictured: Campaign's event entrance opens for a map activity
// whose row has the entrance's picture. The ones of 2018 to 2020 have none, and it said
// "No active event" with ten events open: they get it, and the main event's go first.
func TestLocal_EventEntrance_Pictured(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 30012)) { // Visitors Dyed in Red
		return
	}
	pictured := eventEntrances()
	rows := ClientDerived(time.Now())["activity_template"]
	_, events := rotationMapEvents()
	maps, first := 0, 0
	for _, event := range events {
		for _, id := range event.maps {
			maps++
			row := rows[strconv.FormatUint(uint64(id), 10)]
			if !pictured[id] && row["config_client.entrance_bg"] != eventEntrancePicture {
				t.Errorf("%s (%d): the entrance's picture is %v", event.name, id, row["config_client.entrance_bg"])
			}
			if order, ok := row["config_client.order"]; ok && order == 0 {
				first++
			}
		}
	}
	if maps < 10 || first == 0 {
		t.Errorf("%d map activities, %d of the main event", maps, first)
	}
}
