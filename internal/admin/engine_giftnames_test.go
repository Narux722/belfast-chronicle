package admin

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// TestEngine_Names_PrivateQuartersGifts: the grant form lists every gift of
// the Private Quarters with its name on one line and its picture.
func TestEngine_Names_PrivateQuartersGifts(t *testing.T) {
	data, err := filepath.Abs("../../data")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", data)
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	var names names
	if err := names.load(); err != nil {
		t.Fatal(err)
	}
	gifts := names.search(dropDorm3dGift, "", 100)
	if len(gifts) < 19 {
		t.Fatalf("%d gifts", len(gifts))
	}
	for _, gift := range gifts {
		if strings.Contains(gift.Name, "\n") || !strings.HasPrefix(gift.Icon, "dorm3dicon/") || gift.Icon != strings.ToLower(gift.Icon) {
			t.Errorf("gift %d: name %q, icon %q", gift.ID, gift.Name, gift.Icon)
		}
	}
	if found := names.search(dropDorm3dGift, "maid's guidebook", 5); len(found) != 1 {
		t.Errorf("searching a name broken in two lines finds %v", found)
	}
}
