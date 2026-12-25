//go:build !core

package game

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// withJuusPeriod runs the layer as with a rotation of that period.
func withJuusPeriod(t *testing.T, start, end time.Time) {
	t.Helper()
	recorded := juusLayer
	t.Cleanup(func() { juusLayer = recorded })
	juusLayer.juusSettings = juusSettings{Enabled: true, Archive: true, FollowRotation: true, Texts: true, LocalPictures: true}
	juusLayer.start, juusLayer.end = start, end
	if juusLayer.texts == nil {
		t.Fatal("juus.json is off in the tests' data")
	}
	juusLayer.pictures = "http://10.0.2.2:8090/pic/"
}

// TestLocal_Juus_FeedOfTheRotation: the feed ends where the rotation's period
// does, what came before the period is read and the period's own is new.
func TestLocal_Juus_FeedOfTheRotation(t *testing.T) {
	// December 2023 to May 2024
	withJuusPeriod(t, date(2023, 12, 21, 0, 0), date(2024, 5, 21, 0, 0))
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	var ids []uint32
	want := map[uint32]bool{} // post -> read
	for id, config := range juusPostConfigs {
		ids = append(ids, id)
		at, _ := config.posted()
		if config.Active == 0 && at.Before(juusLayer.end) {
			want[id] = at.Before(juusLayer.start)
		}
	}
	got := juusPostsOf(t, game, com.ID, ids...)
	if len(got) != len(want) || len(want) < 300 || len(want) >= 663 {
		t.Errorf("%d posts, expected %d", len(got), len(want))
	}
	news := 0
	for id, read := range want {
		if got[id] == nil || (got[id].GetIsRead() == 1) != read {
			t.Errorf("post %d: %v, read %v expected", id, got[id], read)
		}
		if !read {
			news++
		}
	}
	if news == 0 {
		t.Error("nothing new in the rotation's own period")
	}

	// a 2026 post isn't there yet, nor does the server push it
	client := fakeClient(com.ID)
	if err := game.handleJuusPostOp(client, &protobuf.CS_11701{Id: proto.Uint32(20018), Cmd: proto.Uint32(juusOpUpdate)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_11702](t, client, 11702); reply.GetResult() == 0 {
		t.Error("pushed a post of a later rotation")
	}

	// an archive post can be liked and commented, and stays read
	like := func(cmd uint32) *protobuf.INS_MESSAGE {
		client := fakeClient(com.ID)
		if err := game.handleJuusPostOp(client, &protobuf.CS_11701{Id: proto.Uint32(54), Cmd: proto.Uint32(cmd)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_11702](t, client, 11702).GetData()
	}
	if post := like(juusOpLike); post.GetIsGood() != 1 || post.GetGood() != juusArchiveLikes(54)+1 || post.GetIsRead() != 1 {
		t.Errorf("liked: %v", post)
	}
	client = fakeClient(com.ID)
	if err := game.handleJuusComment(client, &protobuf.CS_11703{Id: proto.Uint32(54), Discuss: proto.Uint32(54), Index: proto.Uint32(2)}); err != nil {
		t.Fatal(err)
	}
	comment := firstOne[*protobuf.SC_11704](t, client, 11704).GetData().GetPlayerDiscuss()
	if len(comment) != 1 || comment[0].GetText() != "What about meat?" || len(comment[0].NpcReply) != 1 || comment[0].NpcReply[0] != 298 {
		t.Errorf("comment: %v", comment)
	}
}

// TestLocal_Juus_LastRotationAndCalendar: with the last rotation, or with the
// official calendar, every post is there.
func TestLocal_Juus_LastRotationAndCalendar(t *testing.T) {
	// as with a newer client, whose last posts the server doesn't have yet
	const newest = 688
	held := juusPosts[newest]
	delete(juusPosts, newest)
	t.Cleanup(func() { juusPosts[newest] = held })
	for name, start := range map[string]time.Time{"the last rotation": date(2026, 8, 13, 0, 0), "the calendar": {}} {
		withJuusPeriod(t, start, time.Time{})
		shown, news := 0, 0
		for id, config := range juusPostConfigs {
			if config.Active != 0 {
				continue
			}
			if ok, read := localJuusPost(id, false); ok {
				shown++
				if !read {
					news++
				}
			}
		}
		if shown != 673 || (news == 0) != start.IsZero() {
			t.Errorf("%s: %d posts, %d new", name, shown, news)
		}
		// of the posts the game asks for when their time comes, only the ones
		// the server has: it showed "Invalid Input" at every login
		waits := map[string]bool{}
		clientJuus(func(table, key, field string, value any) {
			waits[key] = waits[key] || table == "activity_ins_template" && field == "time"
		})
		asked := 0
		for id, config := range juusPostConfigs {
			if config.Active == 0 {
				continue
			}
			known := juusPosts[id] != nil
			if known {
				asked++
			}
			if waits[strconv.FormatUint(uint64(id), 10)] == known {
				t.Errorf("%s: post %d, known %v, waits %v", name, id, known, !known)
			}
		}
		if asked != 25 {
			t.Errorf("%s: the game asks for %d posts, expected 25", name, asked)
		}
	}
}

// TestLocal_Juus_ClientRows: the game reads the same: the dates of what
// waits for a later rotation, the corrected texts, the pictures' address.
func TestLocal_Juus_ClientRows(t *testing.T) {
	withJuusPeriod(t, date(2023, 12, 21, 0, 0), date(2024, 5, 21, 0, 0))
	rows := map[string]map[string]map[string]any{}
	clientJuus(func(table, key, field string, value any) {
		if rows[table] == nil {
			rows[table] = map[string]map[string]any{}
		}
		if rows[table][key] == nil {
			rows[table][key] = map[string]any{}
		}
		rows[table][key][field] = value
	})
	posts := rows["activity_ins_template"]
	// the posts the server sends (20018, 684) wait for their rotation; one
	// the client keeps (683) isn't sent before its time
	if posts["20018"]["time"] == nil || posts["684"]["time"] == nil || posts["683"]["time"] != nil {
		t.Errorf("dates: %v %v %v", posts["20018"], posts["684"], posts["683"])
	}
	if got, _ := posts["1"]["picture_persist"].(string); !strings.HasPrefix(got, "http://10.0.2.2:8090/pic/chicheng_1%24") {
		t.Errorf("picture of post 1: %q", got)
	}
	if len(rows["activity_ins_chat_group"]) != 26 {
		t.Errorf("%d dated chats moved, expected the 26 (all from October 2024 on)", len(rows["activity_ins_chat_group"]))
	}
	for key, text := range juusLayer.texts {
		if rows["activity_ins_language"][key]["value"] != text {
			t.Errorf("text %s isn't in the game's rows", key)
		}
		if _, ok := juusTexts[key]; !ok || text == "" {
			t.Errorf("text %s isn't one of the client's", key)
		}
	}
	for key, text := range juusTexts {
		if text == "Future Content" || strings.Contains(text, `\"`) {
			t.Errorf("text %s stays as %q", key, text)
		}
	}
	// the post with one picture for both places takes the pack's small one
	if got := localJuusPicture("https://patchwiki.biligame.com/images/blhx/e/e5/a.png", true); got != "http://10.0.2.2:8090/pic/small-a.png" {
		t.Errorf("small picture: %s", got)
	}
}

// TestLocal_Juus_Off: the layer off leaves Juustagram as the official server.
func TestLocal_Juus_Off(t *testing.T) {
	recorded := juusLayer
	t.Cleanup(func() { juusLayer = recorded })
	withConfig(t, "juus.json", text(`{"enabled": false, "archive": true, "follow_rotation": true, "texts": true, "local_pictures": true}`), nil)
	loadJuusLayer()
	if shown, _ := localJuusPost(1, false); shown {
		t.Error("gave a post nobody pushed")
	}
	if got := localJuusPicture("https://blhxusstatic.yo-star.com/pic/a.png", false); got != "https://blhxusstatic.yo-star.com/pic/a.png" {
		t.Errorf("picture %s", got)
	}
	clientJuus(func(table, key, field string, value any) { t.Errorf("sent %s[%s].%s", table, key, field) })
}
