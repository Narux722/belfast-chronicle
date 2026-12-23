package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_NewEducate_TopicAffection: a round's topic gives 10 Affection when
// its chain reaches its drop node, not before, to both characters. With the 50
// a game starts with, five topics reach the 100 the first favor level asks for.
func TestEngine_NewEducate_TopicAffection(t *testing.T) {
	for _, char := range []uint32{1, 2} {
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		ctx := context.Background()
		client := fakeClient(c.ID)
		affection := func() int64 {
			t.Helper()
			ne, err := loadNeGame(ctx, game.DB.Queries, c.ID, char)
			if err != nil {
				t.Fatal(err)
			}
			return ne.Res[ne.resOfType(neResFavor)]
		}
		start := &neGame{neState: newNeGame(char, 0), perm: &nePermanent{Games: 1}}
		start.init()
		start.System = neSysChoose
		if err := saveNeGame(ctx, game.DB.Queries, c.ID, start); err != nil {
			t.Fatal(err)
		}
		before := affection()
		if err := game.handleNewEducateGetTopics(client, &protobuf.CS_29015{Id: proto.Uint32(char)}); err != nil {
			t.Fatal(err)
		}
		ne, err := loadNeGame(ctx, game.DB.Queries, c.ID, char)
		if err != nil || ne.Chat == nil || len(ne.Chat.Chats) != 1 {
			t.Fatalf("character %d: no topic this round (%v)", char, err)
		}
		if err := game.handleNewEducateSelTopic(client, &protobuf.CS_29017{Id: proto.Uint32(char), ChatId: proto.Uint32(ne.Chat.Chats[0])}); err != nil {
			t.Fatal(err)
		}
		if got := affection(); got != before {
			t.Errorf("character %d: %d Affection as the topic starts, had %d", char, got, before)
		}
		for range 50 { // through its nodes, the first option of each
			if ne, err = loadNeGame(ctx, game.DB.Queries, c.ID, char); err != nil {
				t.Fatal(err)
			}
			if ne.Node == 0 {
				break
			}
			branch := uint32(0)
			if node := neNodes[ne.Node]; node.NextType == neNextOption {
				branch = neNextNodes(node)[0]
			}
			if err := game.handleNewEducateTriggerNode(client, &protobuf.CS_29030{Id: proto.Uint32(char), Branch: proto.Uint32(branch)}); err != nil {
				t.Fatal(err)
			}
		}
		if ne.Node != 0 {
			t.Fatalf("character %d: the topic doesn't end, at node %d", char, ne.Node)
		}
		if got := affection(); got != before+neChatAffection {
			t.Errorf("character %d: %d Affection after the topic, expected %d", char, got, before+neChatAffection)
		}
	}
}

// TestEngine_NewEducate_TopicsReachADrop: every topic of the client's table
// leads to a drop node, where its Affection is given.
func TestEngine_NewEducate_TopicsReachADrop(t *testing.T) {
	for id, chat := range neChats {
		if !neChainDrops(chat.Node) {
			t.Errorf("topic %d: its chain has no drop node", id)
		}
	}
}
