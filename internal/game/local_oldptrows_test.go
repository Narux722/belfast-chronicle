//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_RowsOfOldPTConverted: the old-format PT rows ({activity,
// resource, amount}) go to the game in the current format ({activity, 1,
// resource, amount}) through `client-tables`, and no sortie is sent to
// clearing mode because of them (before, the chronological r05 left 80
// campaign stages and the event maps without ambushes or submarines).
func TestLocal_RowsOfOldPTConverted(t *testing.T) {
	rows := oldPTClientRows()
	if len(rows) == 0 {
		t.Skip("no old-format rows in expedition_activity_template")
	}
	derived := ClientDerived(time.Now())["expedition_activity_template"]
	for id, logins := range rows {
		for _, e := range logins {
			if len(e) != 4 || e[1] != dropTypeResource {
				t.Fatalf("expedition %d: entry %v not converted", id, e)
			}
		}
		if _, ok := derived[itoa(id)]; !ok {
			t.Fatalf("expedition %d: it does not go to client-tables", id)
		}
	}
	if oldPTChapter(chapterTemplates[304], time.Now()) {
		t.Error("3-4 is still in forced clearing mode")
	}
}

func itoa(n uint32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
