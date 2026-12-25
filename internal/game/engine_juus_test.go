package game

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// juusPostsOf asks for posts as the client does (CS_11705).
func juusPostsOf(t *testing.T, game *Game, commanderID uint32, ids ...uint32) map[uint32]*protobuf.INS_MESSAGE {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleJuusPosts(client, &protobuf.CS_11705{IdList: ids}); err != nil {
		t.Fatal(err)
	}
	out := map[uint32]*protobuf.INS_MESSAGE{}
	for _, post := range firstOne[*protobuf.SC_11706](t, client, 11706).InsMessageList {
		out[post.GetId()] = post
	}
	return out
}

// TestOracle_Juus_ArchiveOfTheClient: every post the client keeps has its
// options and one answer to each, from the client's own tables; the ones
// checked by hand against the community wiki's English pages, among them a
// post whose text has another number (54 uses ins_41), whose answers have
// answers of their own.
func TestOracle_Juus_ArchiveOfTheClient(t *testing.T) {
	kept := 0
	for id, config := range juusPostConfigs {
		if config.Active != 0 {
			continue
		}
		kept++
		post := juusPosts[id]
		if post == nil || len(post.PlayerDiscuss) != 1 {
			t.Fatalf("post %d: %v", id, post)
		}
		options := post.PlayerDiscuss[0].TextList
		if len(options) == 0 || len(juusOptionReplies[id]) != len(options) {
			t.Errorf("post %d: %d options and %d answers", id, len(options), len(juusOptionReplies[id]))
		}
		if _, ok := config.posted(); !ok {
			t.Errorf("post %d has no date", id)
		}
	}
	if kept != 673 {
		t.Errorf("%d kept posts, client 9.4.85 has 673", kept)
	}

	for _, tc := range []struct {
		post, option uint32
		text         string
		answer       uint32
	}{
		{54, 1, "I see the Royal Maids even study nutrition...", 297},
		{54, 2, "What about meat?", 298},
		{145, 2, "Heard business is booming thanks to your hard work.", 1270},
		{673, 1, "Do I need to be checked, too?", 7525}, // captured
		{673, 2, "Thanks for your hard work. Anything suspicious today?", 7527},
	} {
		options := juusPosts[tc.post].PlayerDiscuss[0].TextList
		if options[tc.option-1] != tc.text {
			t.Errorf("post %d option %d: %q", tc.post, tc.option, options[tc.option-1])
		}
		if got := juusOptionReplies[tc.post][tc.option]; len(got) != 1 || got[0].ID != tc.answer {
			t.Errorf("post %d option %d: answers %v, expected %d", tc.post, tc.option, got, tc.answer)
		}
	}
}

// TestOracle_Juus_PostsOfTheServer: every post the client leaves to the
// server has its content, every comment and answer is a row of the client's
// activity_ins_npc_template (the client reads the character there), and
// every option has answers, with a text. The last four of the client 9.4.88
// (Takahashi, Orage, Max Immelmann and Valparaíso, of December 25 to 28) wait
// for a public source: the server doesn't send them.
func TestOracle_Juus_PostsOfTheServer(t *testing.T) {
	waiting := map[uint32]bool{690: true, 691: true, 692: true, 693: true}
	npcs, err := gamedata.Table[struct {
		Group json.RawMessage `json:"ship_group"`
	}]("activity_ins_npc_template")
	if err != nil {
		t.Fatal(err)
	}
	active := 0
	for id, config := range juusPostConfigs {
		if config.Active != 1 {
			continue
		}
		active++
		post := juusPosts[id]
		if waiting[id] {
			if post != nil {
				t.Errorf("post %d is here: it waits no more", id)
			}
			continue
		}
		if post == nil || post.GetText() == "" || post.GetPicture() == "" || len(post.PlayerDiscuss) != 1 || len(post.NpcDiscuss) == 0 {
			t.Errorf("post %d incomplete: %v", id, post)
			continue
		}
		replies := map[uint32]bool{}
		for _, npc := range post.NpcReply {
			replies[npc.GetId()] = true
		}
		for _, npc := range append(append([]*protobuf.INS_NPC{}, post.NpcDiscuss...), post.NpcReply...) {
			if _, ok := npcs[npc.GetId()]; !ok || npc.GetText() == "" {
				t.Errorf("post %d: comment %d has no row or no text", id, npc.GetId())
			}
			for _, reply := range npc.NpcReply {
				if !replies[reply] {
					t.Errorf("post %d: comment %d names %d, which the post doesn't have", id, npc.GetId(), reply)
				}
			}
		}
		// the two oldest official posts' answers are in the client's tables
		if id == 20001 || id == 20002 {
			continue
		}
		for option := range post.PlayerDiscuss[0].TextList {
			answers := juusOptionReplies[id][uint32(option)+1]
			if len(answers) == 0 {
				t.Errorf("post %d option %d without answers", id, option+1)
			}
			for _, answer := range answers {
				if _, ok := npcs[answer.ID]; !ok || answer.Text == "" || answer.Delay == 0 {
					t.Errorf("post %d option %d: answer %+v", id, option+1, answer)
				}
			}
		}
	}
	if active != 30 {
		t.Errorf("%d posts left to the server, client 9.4.88 has 30", active)
	}
}

// TestOracle_Juus_WhoWritesTheTranslatedPosts: in the posts translated from
// the community wiki, the character the client shows beside each comment and
// each answer (activity_ins_npc_template's ship_group) is the one the wiki
// names there, so no text is on somebody else's line. The groups are the
// wiki's names in the wiki's order, but one: the first answer to L'Opiniatre
// in 20019 is Le Temeraire's in the EN and CN tables, and the wiki gives it to
// Alberto di Giussano.
func TestOracle_Juus_WhoWritesTheTranslatedPosts(t *testing.T) {
	npcs, err := gamedata.Table[struct {
		Group uint32 `json:"ship_group"`
	}]("activity_ins_npc_template")
	if err != nil {
		t.Fatal(err)
	}
	const (
		fantasque, leygues, normandie, cassard, paul = 80110, 80205, 80504, 90115, 90116
		daVinci                                      = 60802
	)
	for _, tc := range []struct {
		post    uint32
		threads [][]uint32 // each comment and what hangs from it
		answers [][]uint32 // by option
	}{
		{684, [][]uint32{{90111, fantasque, 90111, fantasque, 80101, fantasque}, {20215, fantasque}, {110101, fantasque, 110101, 10738}},
			[][]uint32{{fantasque}, {fantasque}}},
		{685, [][]uint32{{cassard, leygues, cassard, cassard}, {30105, 30318, 60501, 60501}},
			[][]uint32{{leygues}, {leygues}}},
		{686, [][]uint32{{70303, normandie}, {70208, daVinci, 20112}, {960005, 960011, 960011, 960005}},
			[][]uint32{{normandie}, {normandie}}},
		{687, [][]uint32{{19902, cassard}, {80201, cassard}, {90103, cassard, 90103, cassard, 90103, 90303, 90102}},
			[][]uint32{{cassard}, {cassard}}},
		{688, [][]uint32{{80801, paul, 80801}, {80602, paul, 80602, paul, 80602}, {20115, paul, 20115}},
			[][]uint32{{paul}, {paul}}},
		{20019, [][]uint32{{daVinci, daVinci, 30303, daVinci, 60304}, {70701, 70205, 20209, 50209, 960021}, {40123, 30105, 20121, 10117},
			{40317, 30116, 10125}, {80104, 80103, 20136, 60803}, {50108, 50205, 50201, 20202}, {30221, 20403, 20603, 20219}, {90107, 50207, 10517}},
			[][]uint32{{50105, 10126, 80106, 20110, 30701}, {20226, 80203, 10107, 49910}}},
	} {
		post := juusPosts[tc.post]
		if post == nil || len(post.NpcDiscuss) != len(tc.threads) || len(post.PlayerDiscuss[0].TextList) != len(tc.answers) {
			t.Errorf("post %d: %v", tc.post, post)
			continue
		}
		who := func(id uint32) uint32 { return npcs[id].Group }
		for i, thread := range tc.threads {
			// the server sends the newest comment first
			comment := post.NpcDiscuss[len(tc.threads)-1-i]
			got := []uint32{who(comment.GetId())}
			for _, reply := range comment.NpcReply {
				got = append(got, who(reply))
			}
			if !slices.Equal(got, thread) {
				t.Errorf("post %d comment %d: written by %v, the wiki has %v", tc.post, i+1, got, thread)
			}
		}
		for i, answers := range tc.answers {
			var got []uint32
			for _, answer := range juusOptionReplies[tc.post][uint32(i)+1] {
				got = append(got, who(answer.ID))
			}
			if !slices.Equal(got, answers) {
				t.Errorf("post %d option %d: answered by %v, the wiki has %v", tc.post, i+1, got, answers)
			}
		}
	}
}

// TestEngine_Juus_NewCommanderHasNoPosts: a post is the commander's once it
// was pushed to them (every SC_11706 of a new commander's capture is empty),
// and the operations on one that isn't are refused.
func TestEngine_Juus_NewCommanderHasNoPosts(t *testing.T) {
	t.Cleanup(extDefaults["juusPostExt"]())
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	if got := juusPostsOf(t, game, com.ID, 1, 673, 674, 20018); len(got) != 0 {
		t.Errorf("a new commander got %d posts", len(got))
	}
	client := fakeClient(com.ID)
	if err := game.handleJuusPostOp(client, &protobuf.CS_11701{Id: proto.Uint32(1), Cmd: proto.Uint32(juusOpLike)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_11702](t, client, 11702); reply.GetResult() == 0 {
		t.Error("liked a post it doesn't have")
	}
	// a post still on the server is pushed when the game asks for it
	client = fakeClient(com.ID)
	if err := game.handleJuusPostOp(client, &protobuf.CS_11701{Id: proto.Uint32(20018), Cmd: proto.Uint32(juusOpUpdate)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_11702](t, client, 11702); reply.GetResult() != 0 || len(reply.GetData().GetNpcDiscuss()) != 7 {
		t.Errorf("post 20018: result %d, %d comments", reply.GetResult(), len(reply.GetData().GetNpcDiscuss()))
	}
	if got := juusPostsOf(t, game, com.ID, 20018); got[20018] == nil {
		t.Error("the pushed post isn't kept")
	}
}

// TestEngine_Juus_AnswerWrittenWhenItsTimeComes: the answers to a comment
// go empty until their time, as captured, and with their text from then on
// (the client asks again for the empty ones whose time passed).
func TestEngine_Juus_AnswerWrittenWhenItsTimeComes(t *testing.T) {
	t.Cleanup(extDefaults["juusPostExt"]())
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	const id = 20015
	client := fakeClient(com.ID)
	if err := game.handleJuusPostOp(client, &protobuf.CS_11701{Id: proto.Uint32(id), Cmd: proto.Uint32(juusOpUpdate)}); err != nil {
		t.Fatal(err)
	}
	client = fakeClient(com.ID)
	if err := game.handleJuusComment(client, &protobuf.CS_11703{Id: proto.Uint32(id), Discuss: proto.Uint32(id), Index: proto.Uint32(2)}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_11704](t, client, 11704)
	if reply.GetResult() != 0 {
		t.Fatalf("comment refused: %d", reply.GetResult())
	}
	answers := func(post *protobuf.INS_MESSAGE) (written, empty int) {
		ids := map[uint32]bool{}
		for _, answer := range post.PlayerDiscuss[0].NpcReply {
			ids[answer] = true
		}
		if len(ids) != 8 {
			t.Fatalf("%d answers, the capture has 8", len(ids))
		}
		for _, npc := range post.NpcReply {
			if !ids[npc.GetId()] {
				continue
			}
			if npc.GetText() == "" {
				empty++
			} else {
				written++
			}
		}
		return written, empty
	}
	if written, empty := answers(reply.Data); written != 0 || empty != 8 {
		t.Errorf("right after commenting: %d written, %d empty", written, empty)
	}
	rows, err := game.DB.ListJuusPosts(ctx, com.ID)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	at := time.Unix(int64(rows[0].CommentTime), 0)
	if written, empty := answers(juusMessage(rows[0], at.Add(100*time.Second))); written != 3 || empty != 5 { // 56, 76 and 96 s
		t.Errorf("100 s later: %d written, %d empty", written, empty)
	}
	if written, empty := answers(juusMessage(rows[0], at.Add(time.Hour))); written != 8 || empty != 0 {
		t.Errorf("an hour later: %d written, %d empty", written, empty)
	}
	// one comment a post
	client = fakeClient(com.ID)
	if err := game.handleJuusComment(client, &protobuf.CS_11703{Id: proto.Uint32(id), Discuss: proto.Uint32(id), Index: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_11704](t, client, 11704); reply.GetResult() == 0 {
		t.Error("commented twice")
	}
}

// TestEngine_Juus_RedPacketOnce: the chats' red packets (the type 3 lines)
// give their gold, once.
func TestEngine_Juus_RedPacketOnce(t *testing.T) {
	if len(juusRedPackets) != 6 {
		t.Errorf("%d red packets, the client's tables have 6", len(juusRedPackets))
	}
	topics, err := gamedata.Table[struct {
		Content []uint32 `json:"content"`
	}]("activity_ins_chat_group")
	if err != nil {
		t.Fatal(err)
	}
	const line = 2447 // packet 1000: 648 gold
	var topic uint32
	for id, row := range topics {
		for _, word := range row.Content {
			if word == line {
				topic = id
			}
		}
	}
	if topic == 0 {
		t.Fatal("no topic has the line")
	}
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	if err := game.handleJuusActivateTopics(fakeClient(com.ID), &protobuf.CS_11722{ChatGroupIdList: []uint32{topic}}); err != nil {
		t.Fatal(err)
	}
	open := func() *protobuf.SC_11713 {
		client := fakeClient(com.ID)
		if err := game.handleJuusChatReply(client, &protobuf.CS_11712{ChatGroupId: proto.Uint32(topic), ChatId: proto.Uint32(line), Value: proto.Uint32(1000)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_11713](t, client, 11713)
	}
	before := resources(t, game, com.ID)[ResourceGold]
	first := open()
	if first.GetResult() != 0 || len(first.DropList) != 1 || first.DropList[0].GetNumber() != 648 {
		t.Errorf("the packet gave %v (result %d)", first.DropList, first.GetResult())
	}
	if again := open(); again.GetResult() == 0 || len(again.DropList) != 0 {
		t.Errorf("opened twice: %v", again)
	}
	if got := resources(t, game, com.ID)[ResourceGold] - before; got != 648 {
		t.Errorf("%d gold, expected 648", got)
	}
}

// TestEngine_Juus_ChatKeepsItsTopic: a chat shows the topic it began with
// when another one unlocks, in the client (CreateNewChat,
// InstagramTopic:Activate) and at the next login (SC_11711); the one the
// commander picks later stays too.
func TestEngine_Juus_ChatKeepsItsTopic(t *testing.T) {
	var first, second uint32
	for _, id := range sortedKeys(juusTopicConfigs) {
		for _, other := range sortedKeys(juusTopicConfigs) {
			if first == 0 && other > id && juusTopicConfigs[other].ShipGroup == juusTopicConfigs[id].ShipGroup && juusTopicExt(id) && juusTopicExt(other) {
				first, second = id, other
			}
		}
	}
	if first == 0 {
		t.Fatal("no chat has two topics")
	}
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	shown := func() uint32 {
		chats, err := game.juusGroups(context.Background(), com.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, chat := range chats.GetGroups() {
			if chat.GetId() == juusTopicConfigs[first].ShipGroup {
				return chat.GetCurChatGroup()
			}
		}
		return 0
	}
	for _, id := range []uint32{first, second} {
		if err := game.handleJuusActivateTopics(fakeClient(com.ID), &protobuf.CS_11722{ChatGroupIdList: []uint32{id}}); err != nil {
			t.Fatal(err)
		}
		if got := shown(); got != first {
			t.Fatalf("after unlocking %d the chat shows %d, the client keeps %d", id, got, first)
		}
	}
	if err := game.handleJuusTopic(fakeClient(com.ID), &protobuf.CS_11718{ChatGroupId: proto.Uint32(second)}); err != nil {
		t.Fatal(err)
	}
	if got := shown(); got != second {
		t.Fatalf("the topic picked was %d, the chat shows %d", second, got)
	}
}
