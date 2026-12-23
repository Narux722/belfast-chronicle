package packets

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Handler_EmptyRequest: the one byte the client sends as the body
// of a request with nothing in it is the empty message, for a request made of
// lists alone. One with required fields isn't decoded from it, nor is a body
// cut short.
func TestEngine_Handler_EmptyRequest(t *testing.T) {
	var got []int
	Handle(func(client *connection.Client, req *protobuf.CS_14008) error {
		got = append(got, len(req.GetEquipList()))
		return nil
	})
	asked := 0
	Handle(func(client *connection.Client, req *protobuf.CS_15002) error {
		asked++
		return nil
	})
	full, err := proto.Marshal(&protobuf.CS_14008{EquipList: []*protobuf.EQUIPINFO{{Id: proto.Uint32(1000), Count: proto.Uint32(1)}}})
	if err != nil {
		t.Fatal(err)
	}
	client := &connection.Client{}
	for _, tc := range []struct {
		name   string
		packet int
		body   []byte
		pieces int // what CS_14008 gets, -1 when it isn't run
	}{
		{"nothing", 14008, nil, 0},
		{"an empty message", 14008, []byte{1}, 0},
		{"none", 14008, []byte{0}, 0},
		{"a piece", 14008, full, 1},
		{"a piece cut short", 14008, full[:len(full)-1], -1},
		{"two bytes that are no message", 14008, []byte{0, 0}, -1},
		{"required fields missing", 15002, []byte{1}, -1},
	} {
		got = nil
		err := Dispatch(client, tc.packet, tc.body)
		if tc.pieces < 0 {
			if err == nil || len(got) != 0 || asked != 0 {
				t.Errorf("%s: %v, decoded", tc.name, err)
			}
			continue
		}
		if err != nil || len(got) != 1 || got[0] != tc.pieces {
			t.Errorf("%s: %v, pieces %v", tc.name, err, got)
		}
	}
}
