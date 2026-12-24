package game

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// juusPosts are the Juus posts the client can't build from its tables
// (activity_ins_template is_active 1: InitByServer), as first pushed by the
// official server: an SC_11706 in text format, server/juus_posts.txtpb of the
// data dir. Without it there are no posts.
var juusPosts map[uint32]*protobuf.INS_MESSAGE

// motor: juus_posts.wiki.txtpb, the same for the posts nobody captured,
// translated from the community wiki's copy of another region's server; a
// captured post goes before it. The posts the client keeps itself come from
// its tables (juusarchive.go).
func loadJuusPosts() error {
	juusPosts = map[uint32]*protobuf.INS_MESSAGE{}
	for _, file := range []string{"juus_posts.wiki.txtpb", "juus_posts.txtpb"} { // motor: the captured ones go over the translated ones
		text, err := gamedata.ServerFile(file)
		if err != nil {
			return err
		}
		if text == nil {
			continue
		}
		var list protobuf.SC_11706
		if err := prototext.Unmarshal(text, &list); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		for _, post := range list.InsMessageList {
			juusPosts[post.GetId()] = post
		}
	}
	return nil
}

// juusReply is an NPC answer to the commander's comment, posted delay
// seconds after it. Text is the answer's, for the posts the client doesn't
// keep.
type juusReply struct {
	ID    uint32 `json:"id"`
	Delay uint32 `json:"delay"`
	Text  string `json:"text"` // motor: see loadJuusOptionReplies
}

// juusOptionReplies are the NPC answers to a comment option (post id ->
// 1-based option -> answers), as the official server posted them:
// activity_ins_npc_template has the answers' ids but not which option they
// answer nor when. They are server content, server/juus_option_replies.json
// of the data dir ({"<post id>": {"<option>": [{"id": .., "delay": ..}]}});
// options it doesn't list, or all of them without the file, get no answer.
//
// motor: juus_option_replies.wiki.json has the answers of every post the
// client doesn't keep, with their texts: no capture holds one once written
// (the official server sends it empty and the client asks again when its
// time comes, InstagramComment:TimeOutAndTxtIsEmpty). The ids are the gaps
// activity_ins_npc_template leaves after each post's comments, in order,
// and their characters are the ones that answer in the community wiki's
// copy; the texts are translated from it. The captured delays stay.
var juusOptionReplies map[uint32]map[uint32][]juusReply

func loadJuusOptionReplies() error {
	juusOptionReplies = map[uint32]map[uint32][]juusReply{} // motor: both files
	captured := map[uint32]uint32{}                         // answer id -> delay
	for _, file := range []string{"juus_option_replies.json", "juus_option_replies.wiki.json"} {
		text, err := gamedata.ServerFile(file)
		if err != nil {
			return err
		}
		if text == nil {
			continue
		}
		var posts map[uint32]map[uint32][]juusReply
		if err := json.Unmarshal(text, &posts); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		for id, options := range posts {
			for option, replies := range options {
				for i, reply := range replies {
					if delay, ok := captured[reply.ID]; ok {
						replies[i].Delay = delay
					}
					captured[reply.ID] = replies[i].Delay
				}
				if juusOptionReplies[id] == nil {
					juusOptionReplies[id] = map[uint32][]juusReply{}
				}
				juusOptionReplies[id][option] = replies
			}
		}
	}
	return nil
}

// CS_11701 cmd values (ActivityConst.INSTAGRAM_OP_*)
const (
	juusOpUpdate   = 1 // also sent to activate a post once its time came
	juusOpLike     = 3
	juusOpShare    = 4 // motor: INSTAGRAM_OP_SHARE
	juusOpMarkRead = 5
)

// activity_ins_chat_group row: a chat topic and the character it is with
type juusTopicConfig struct {
	ShipGroup uint32 `json:"ship_group"`
}

// activity_ins_chat_language row: a chat line; type 3 is a red packet whose
// param is an activity_ins_redpackage id (a number or a string), 4 a sticker
// motor: 3, not 4 (InstagramTopic:GetLatestCharacterWord, the six lines of
// the table): no red packet gave its gold
type juusWordConfig struct {
	Type  uint32          `json:"type"`
	Param json.RawMessage `json:"param"`
}

const juusWordRedPacket = 3 // motor: see juusWordConfig

// activity_ins_redpackage row: content is the drop
type juusRedPacketConfig struct {
	Content []uint32 `json:"content"`
}

var (
	juusTopicConfigs map[uint32]juusTopicConfig
	// juusRedPackets are the drops of the red packet chat lines, by
	// activity_ins_chat_language id
	juusRedPackets map[uint32][]uint32
)

// loadJuusData reads the Juus chats and the posts the server sends.
func loadJuusData() error {
	var words map[uint32]juusWordConfig
	var packets map[uint32]juusRedPacketConfig
	err := gamedata.LoadAll(
		gamedata.Load("activity_ins_chat_group", &juusTopicConfigs),
		gamedata.Load("activity_ins_chat_language", &words),
		gamedata.Load("activity_ins_redpackage", &packets),
		gamedata.Load("activity_ins_ship_group_template", &juusChatConfigs),
		gamedata.Load("activity_ins_template", &juusPostConfigs), // motor: juusarchive.go
		loadJuusPosts,
		loadJuusOptionReplies,
	)
	if err != nil {
		return err
	}
	if err := loadJuusArchive(); err != nil { // motor: juusarchive.go, on top of the two above
		return err
	}
	juusRedPackets = map[uint32][]uint32{}
	for chatID, word := range words {
		if word.Type != juusWordRedPacket {
			continue
		}
		var id uint64
		var text string
		var number float64
		if json.Unmarshal(word.Param, &text) == nil {
			id, _ = strconv.ParseUint(text, 10, 32)
		} else if json.Unmarshal(word.Param, &number) == nil {
			id = uint64(number)
		}
		if packet, ok := packets[uint32(id)]; ok && len(packet.Content) >= 3 {
			juusRedPackets[chatID] = packet.Content
		}
	}
	return nil
}

// juusMessage is a post as the commander sees it: liked, read, and their
// comment with the answers it got.
// motor: an answer's text once its time has come at now (juusReply.Text),
// and the pictures through juusPictureExt
func juusMessage(row db.CommanderJuusPost, now time.Time) *protobuf.INS_MESSAGE {
	base, ok := juusPosts[row.PostID]
	if !ok {
		return nil
	}
	post := proto.Clone(base).(*protobuf.INS_MESSAGE)
	if post.GetPicture() != "" {
		post.Picture = proto.String(juusPictureExt(post.GetPicture(), false)) // motor: an extension point (motor_ext.go)
	}
	if post.GetOalistPic() != "" {
		post.OalistPic = proto.String(juusPictureExt(post.GetOalistPic(), true)) // motor: an extension point (motor_ext.go)
	}
	kept := juusKeptPost(row.PostID)
	if row.IsGood {
		post.IsGood = proto.Uint32(1)
		post.Good = proto.Uint32(post.GetGood() + 1)
	}
	if row.IsRead {
		post.IsRead = proto.Uint32(1)
	}
	if row.CommentDiscuss != 0 {
		for _, discuss := range post.PlayerDiscuss {
			index := int(row.CommentIndex) - 1
			if discuss.GetId() != row.CommentDiscuss || index < 0 || index >= len(discuss.TextList) {
				continue
			}
			discuss.Text = proto.String(discuss.TextList[index])
			discuss.TextList = nil
			discuss.Time = proto.Uint32(row.CommentTime)
			for _, reply := range juusOptionReplies[row.PostID][row.CommentIndex] {
				discuss.NpcReply = append(discuss.NpcReply, reply.ID)
				if kept { // motor: the client has the answer, with its time
					continue
				}
				text := "" // the capture sends none before its time
				if at := row.CommentTime + reply.Delay; int64(at) <= now.Unix() {
					text = reply.Text
				}
				post.NpcReply = append(post.NpcReply, &protobuf.INS_NPC{
					Id:   proto.Uint32(reply.ID),
					Time: proto.Uint32(row.CommentTime + reply.Delay),
					Text: proto.String(text), // motor: written once its time comes
				})
			}
		}
	}
	return post
}

// juusKeptPost is whether the client keeps the post itself (juusarchive.go).
func juusKeptPost(id uint32) bool {
	config, ok := juusPostConfigs[id]
	return ok && config.Active == 0
}

// juusRow is the commander's row of a post, made now for a post that is
// theirs without one (juusPostExt); sql.ErrNoRows when it isn't theirs.
// motor: the post operations below went straight to the row
func (game *Game) juusRow(ctx context.Context, commanderID, id uint32) (db.CommanderJuusPost, error) {
	key := db.GetJuusPostParams{CommanderID: commanderID, PostID: id}
	row, err := game.DB.GetJuusPost(ctx, key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return row, err
	}
	has := err == nil
	shown, read := juusPostExt(id, has) // motor: an extension point (motor_ext.go)
	if !shown || juusPosts[id] == nil {
		return row, sql.ErrNoRows
	}
	if has {
		return row, nil
	}
	if err := game.DB.CreateJuusPost(ctx, db.CreateJuusPostParams{CommanderID: commanderID, PostID: id}); err != nil {
		return row, err
	}
	if read {
		return game.DB.ReadJuusPost(ctx, db.ReadJuusPostParams{CommanderID: commanderID, PostID: id})
	}
	return game.DB.GetJuusPost(ctx, key)
}

// handleJuusPosts answers the client asking for posts by id
// (RequestNew/OldInstagramDataCommand) with the ones pushed to the commander;
// a new commander has none (every SC_11706 of the capture is empty).
// motor: and with the ones juusPostExt gives without a row
func (game *Game) handleJuusPosts(client *connection.Client, req *protobuf.CS_11705) error {
	rows, err := game.DB.ListJuusPosts(context.Background(), client.CommanderID)
	if err != nil {
		return err
	}
	byID := make(map[uint32]db.CommanderJuusPost, len(rows))
	for _, row := range rows {
		byID[row.PostID] = row
	}
	reply := &protobuf.SC_11706{}
	now := time.Now() // motor: for the answers' texts
	for _, id := range req.GetIdList() {
		row, ok := byID[id]
		shown, read := juusPostExt(id, ok) // motor: an extension point (motor_ext.go)
		if !shown {
			continue
		}
		if !ok {
			row = db.CommanderJuusPost{CommanderID: client.CommanderID, PostID: id, IsRead: read}
		}
		if post := juusMessage(row, now); post != nil {
			reply.InsMessageList = append(reply.InsMessageList, post)
		}
	}
	return client.Send(reply)
}

// handleJuusPostOp answers InstagramActivityCommand on a post: cmd 1
// activates it (the client's timer sends it once the post's time came) or
// refreshes it, 3 likes, 4 shares, 5 marks it read. The reply is the post.
func (game *Game) handleJuusPostOp(client *connection.Client, req *protobuf.CS_11701) error {
	ctx := context.Background()
	// motor: a post the client keeps isn't activated: it is the commander's or
	// it isn't
	if req.GetCmd() == juusOpUpdate && !juusKeptPost(req.GetId()) {
		if shown, _ := juusPostExt(req.GetId(), true); juusPosts[req.GetId()] == nil || !shown { // motor: an extension point (motor_ext.go)
			logger.WithFields("Juus", logger.FieldValue("id", req.GetId()), logger.FieldValue("cmd", req.GetCmd())).Warn("post op refused: not a known post")
			return client.Send(&protobuf.SC_11702{Result: result(errRefused)})
		}
		if err := game.DB.CreateJuusPost(ctx, db.CreateJuusPostParams{CommanderID: client.CommanderID, PostID: req.GetId()}); err != nil {
			return err
		}
	}
	row, err := game.juusRow(ctx, client.CommanderID, req.GetId()) // motor: juusRow
	if err == nil {
		switch req.GetCmd() {
		case juusOpLike:
			row, err = game.DB.LikeJuusPost(ctx, db.LikeJuusPostParams{CommanderID: client.CommanderID, PostID: req.GetId()})
		case juusOpMarkRead:
			row, err = game.DB.ReadJuusPost(ctx, db.ReadJuusPostParams{CommanderID: client.CommanderID, PostID: req.GetId()})
		}
	}
	if events := juusOpEvents(req.GetCmd()); err == nil && len(events) > 0 { // motor: a Polaris post liked or shared (eventmissionkinds.go)
		err = game.tx(ctx, client, func(tx *Tx) error { // motor: idem
			tx.event(events...) // motor: idem
			return nil          // motor: idem
		}) // motor: idem
	}
	if errors.Is(err, sql.ErrNoRows) {
		// not a post the commander has
		logger.WithFields("Juus", logger.FieldValue("id", req.GetId()), logger.FieldValue("cmd", req.GetCmd())).Warn("post op refused: commander doesn't have the post")
		return client.Send(&protobuf.SC_11702{Result: result(errRefused)})
	} else if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11702{Result: result(nil), Data: juusMessage(row, time.Now())}) // motor: the answers due by now
}

// handleJuusComment posts the comment option the commander picked (discuss is
// the post's player_discuss id, index the 1-based option), the reply is the
// post with it and the NPC answers.
func (game *Game) handleJuusComment(client *connection.Client, req *protobuf.CS_11703) error {
	ctx := context.Background()
	key := db.GetJuusPostParams{CommanderID: client.CommanderID, PostID: req.GetId()}
	row, err := game.juusRow(ctx, client.CommanderID, req.GetId()) // motor: juusRow
	if errors.Is(err, sql.ErrNoRows) {
		return client.Send(&protobuf.SC_11704{Result: result(errRefused)})
	} else if err != nil {
		return err
	}
	valid := false
	if post := juusMessage(row, time.Now()); post != nil && row.CommentDiscuss == 0 { // motor: as above
		for _, discuss := range post.PlayerDiscuss {
			if discuss.GetId() == req.GetDiscuss() && req.GetIndex() >= 1 && int(req.GetIndex()) <= len(discuss.TextList) {
				valid = true
			}
		}
	}
	if !valid {
		return client.Send(&protobuf.SC_11704{Result: result(errRefused)})
	}
	if err := game.DB.CommentJuusPost(ctx, db.CommentJuusPostParams{
		CommentDiscuss: req.GetDiscuss(),
		CommentIndex:   req.GetIndex(),
		CommentTime:    uint32(time.Now().Unix()),
		CommanderID:    client.CommanderID,
		PostID:         req.GetId(),
	}); err != nil {
		return err
	}
	if row, err = game.DB.GetJuusPost(ctx, key); err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11704{Result: result(nil), Data: juusMessage(row, time.Now())}) // motor: as above
}

// juusGroups is SC_11711, the Juus chats (InstagramChatProxy): the unlocked
// topics grouped by character, each with the commander's answers, and the
// chat's settings: background skin, care, and the topic shown (the one the
// commander picked or the chat began with, see handleJuusActivateTopics; the
// latest one unlocked in a chat older than that). CS_11710 replies with it.
func (game *Game) juusGroups(ctx context.Context, commanderID uint32) (*protobuf.SC_11711, error) {
	topics, err := game.DB.ListJuusTopics(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	rows, err := game.DB.ListJuusGroups(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	settings := make(map[uint32]db.CommanderJuusGroup, len(rows))
	for _, row := range rows {
		settings[row.GroupID] = row
	}
	replies, err := game.DB.ListJuusReplies(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	answers := map[uint32][]*protobuf.KEYVALUE_P11{}
	for _, reply := range replies {
		answers[reply.TopicID] = append(answers[reply.TopicID], &protobuf.KEYVALUE_P11{Key: proto.Uint32(reply.ChatID), Value: proto.Uint32(reply.Value)})
	}
	msg := &protobuf.SC_11711{}
	groups := map[uint32]*protobuf.JUUS_GROUP{}
	for _, topic := range topics {
		if !juusTopicExt(topic.TopicID) { // motor: an extension point (motor_ext.go)
			continue
		}
		shipGroup := juusTopicConfigs[topic.TopicID].ShipGroup
		group, ok := groups[shipGroup]
		if !ok {
			group = &protobuf.JUUS_GROUP{Id: proto.Uint32(shipGroup)}
			groups[shipGroup] = group
			msg.Groups = append(msg.Groups, group)
		}
		group.CurChatGroup = proto.Uint32(topic.TopicID)
		readFlag := uint32(0)
		if topic.ReadFlag {
			readFlag = 1
		}
		chat := &protobuf.JUUS_CHAT_GROUP{Id: proto.Uint32(topic.TopicID), OpTime: proto.Uint32(topic.OpTime), ReadFlag: proto.Uint32(readFlag), ReplyList: answers[topic.TopicID]}
		group.ChatGroupList = append(group.ChatGroupList, chat)
	}
	for _, group := range msg.Groups {
		setting := settings[group.GetId()]
		group.SkinId, group.Favorite = proto.Uint32(setting.SkinID), proto.Uint32(setting.Favorite)
		if setting.CurTopic == 0 {
			continue
		}
		for _, chat := range group.ChatGroupList {
			if chat.GetId() == setting.CurTopic {
				group.CurChatGroup = proto.Uint32(setting.CurTopic)
			}
		}
	}
	return msg, nil
}

// activity_ins_ship_group_template row: a chat's character, type 1 a ship
// (its id is the ship group), 2 a group chat
type juusChatConfig struct {
	Type uint32 `json:"type"`
}

const juusChatShip = 1

var juusChatConfigs map[uint32]juusChatConfig

// juusChatGroup tells whether the commander has a chat with group: one of
// its topics unlocked.
func (game *Game) juusChatGroup(ctx context.Context, commanderID, group uint32) (bool, error) {
	topics, err := game.DB.ListJuusTopics(ctx, commanderID)
	if err != nil {
		return false, err
	}
	for _, topic := range topics {
		if juusTopicConfigs[topic.TopicID].ShipGroup == group {
			return true, nil
		}
	}
	return false, nil
}

// juusSkinAllowed is whether a ship's chat can take skinID as background,
// the skins InstagramChat:GetSkins offers unlocked: the ship's own or one
// its group shares (ship_data_group share_group_id), owned, or its default
// skin once the ship is in the archives, its oath skin once oathed, its
// retrofit skin once retrofitted (the lockFrame of the background picker,
// juuschat_background_tip2).
func (game *Game) juusSkinAllowed(ctx context.Context, commanderID, group, skinID uint32) (bool, error) {
	skin, ok := shipSkins[skinID]
	if !ok || (skin.group != group && !slices.Contains(shareGroups[group], skin.group)) {
		return false, nil
	}
	owned, err := ownedSkins(ctx, game.DB.Queries, commanderID, time.Now())
	if err != nil {
		return false, err
	}
	if hasSkin(owned, skinID) {
		return true, nil
	}
	groups, err := game.DB.ListShipGroups(ctx, commanderID)
	if err != nil {
		return false, err
	}
	for _, row := range groups {
		if row.GroupID != skin.group {
			continue
		}
		switch skin.skinType {
		case skinTypeDefault:
			return true, nil
		case skinTypePropose:
			return row.MarryFlag > 0, nil
		case skinTypeRemake:
			return row.Trans, nil
		}
	}
	return false, nil
}

// handleJuusSkin sets a ship chat's background skin (InstagramChatCommand
// SET_SKIN, CS_11714); 0 goes back to the ship's painting.
func (game *Game) handleJuusSkin(client *connection.Client, req *protobuf.CS_11714) error {
	ctx := context.Background()
	group, skinID := req.GetGroupId(), req.GetSkinId()
	ok, err := game.juusChatGroup(ctx, client.CommanderID, group)
	if err == nil && ok {
		ok = juusChatConfigs[group].Type == juusChatShip
	}
	if err == nil && ok && skinID != 0 {
		ok, err = game.juusSkinAllowed(ctx, client.CommanderID, group, skinID)
	}
	if err != nil {
		return err
	}
	if !ok {
		return client.Send(&protobuf.SC_11715{Result: result(errRefused)})
	}
	if err := game.DB.SetJuusGroupSkin(ctx, db.SetJuusGroupSkinParams{CommanderID: client.CommanderID, GroupID: group, SkinID: skinID}); err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11715{Result: result(nil)})
}

// handleJuusCare sets a chat's care flag (InstagramChatCommand SET_CARE,
// CS_11716): 1 cared for, 0 not, as the care button toggles it.
func (game *Game) handleJuusCare(client *connection.Client, req *protobuf.CS_11716) error {
	ctx := context.Background()
	ok, err := game.juusChatGroup(ctx, client.CommanderID, req.GetGroupId())
	if err != nil {
		return err
	}
	if !ok || req.GetValue() > 1 {
		return client.Send(&protobuf.SC_11717{Result: result(errRefused)})
	}
	if err := game.DB.SetJuusGroupFavorite(ctx, db.SetJuusGroupFavoriteParams{CommanderID: client.CommanderID, GroupID: req.GetGroupId(), Favorite: req.GetValue()}); err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11717{Result: result(nil)})
}

// handleJuusTopic sets the topic a chat shows (InstagramChatCommand
// SET_TOPIC, CS_11718): one of its topics the commander unlocked (the topic
// picker only lists the active ones).
func (game *Game) handleJuusTopic(client *connection.Client, req *protobuf.CS_11718) error {
	ctx := context.Background()
	id := req.GetChatGroupId()
	topics, err := game.DB.ListJuusTopics(ctx, client.CommanderID)
	if err != nil {
		return err
	}
	config, ok := juusTopicConfigs[id]
	unlocked := slices.ContainsFunc(topics, func(topic db.ListJuusTopicsRow) bool { return topic.TopicID == id })
	if !ok || !unlocked {
		return client.Send(&protobuf.SC_11719{Result: result(errRefused)})
	}
	if err := game.DB.SetJuusGroupTopic(ctx, db.SetJuusGroupTopicParams{CommanderID: client.CommanderID, GroupID: config.ShipGroup, CurTopic: id}); err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11719{Result: result(nil)})
}

// handleJuusGroups answers InstagramChatCommand with the commander's Juus
// chats (SC_11711).
func (game *Game) handleJuusGroups(client *connection.Client, req *protobuf.CS_11710) error {
	groups, err := game.juusGroups(context.Background(), client.CommanderID)
	if err != nil {
		return err
	}
	return client.Send(groups)
}

// handleJuusActivateTopics unlocks chat topics (InstagramChatCommand
// ACTIVATE_TOPIC): one result per topic, 0 when it exists, and the unlock
// time. A new chat shows its first topic and a chat keeps showing the one it
// did, as the client leaves them (CreateNewChat, InstagramTopic:Activate).
func (game *Game) handleJuusActivateTopics(client *connection.Client, req *protobuf.CS_11722) error {
	ctx := context.Background()
	now := uint32(time.Now().Unix())
	// motor: the topic each chat shows, kept
	chats, err := game.juusGroups(ctx, client.CommanderID)
	if err != nil {
		return err
	}
	shown := map[uint32]uint32{}
	for _, chat := range chats.GetGroups() {
		shown[chat.GetId()] = chat.GetCurChatGroup()
	}
	reply := &protobuf.SC_11723{OpTime: proto.Uint32(now)}
	for _, id := range req.GetChatGroupIdList() {
		config, ok := juusTopicConfigs[id] // motor: the topic's chat
		if !ok {
			reply.ResultList = append(reply.ResultList, *result(errRefused))
			continue
		}
		// motor: whether it was locked
		added, err := game.DB.ActivateJuusTopic(ctx, db.ActivateJuusTopicParams{CommanderID: client.CommanderID, TopicID: id, OpTime: now})
		if err != nil {
			return err
		}
		if added > 0 { // motor: the topic the chat shows
			if shown[config.ShipGroup] == 0 {
				shown[config.ShipGroup] = id
			}
			if err := game.DB.SetJuusGroupTopic(ctx, db.SetJuusGroupTopicParams{CommanderID: client.CommanderID, GroupID: config.ShipGroup, CurTopic: shown[config.ShipGroup]}); err != nil {
				return err
			}
		}
		reply.ResultList = append(reply.ResultList, *result(nil))
	}
	return client.Send(reply)
}

// handleJuusChatReply records the commander's answer in a chat topic
// (InstagramChatCommand REPLY: chat_id is the line answered, value the
// option); opening a red packet line gives its activity_ins_redpackage
// content.
func (game *Game) handleJuusChatReply(client *connection.Client, req *protobuf.CS_11712) error {
	ctx := context.Background()
	now := uint32(time.Now().Unix())
	reply := &protobuf.SC_11713{Result: result(nil), OpTime: proto.Uint32(now)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		touched, err := tx.TouchJuusTopic(ctx, db.TouchJuusTopicParams{OpTime: now, CommanderID: client.CommanderID, TopicID: req.GetChatGroupId()})
		if err != nil {
			return err
		}
		if touched == 0 {
			reply.Result = result(errRefused)
			return nil
		}
		// motor: a red packet opens once (InstagramTopic:RedPacketGotFlag)
		if _, ok := juusRedPackets[req.GetChatId()]; ok {
			replies, err := tx.ListJuusReplies(ctx, client.CommanderID)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(replies, func(reply db.ListJuusRepliesRow) bool {
				return reply.TopicID == req.GetChatGroupId() && reply.ChatID == req.GetChatId()
			}) {
				return errRefused
			}
		}
		if err := tx.AddJuusReply(ctx, db.AddJuusReplyParams{CommanderID: client.CommanderID, TopicID: req.GetChatGroupId(), ChatID: req.GetChatId(), Value: req.GetValue()}); err != nil {
			return err
		}
		drop, ok := juusRedPackets[req.GetChatId()]
		if !ok {
			return nil
		}
		reply.DropList = configDrops([][]uint32{drop})
		return tx.grantDrops(reply.DropList)
	})
	if err != nil && !refused(err) { // motor: an open red packet is refused
		return err
	}
	if err != nil { // motor: an open red packet
		reply = &protobuf.SC_11713{Result: result(err), OpTime: proto.Uint32(now)}
	}
	return client.Send(reply)
}

// handleJuusTopicsRead marks chat topics read (InstagramChatCommand
// SET_READTIP), all of them when the list is empty.
func (game *Game) handleJuusTopicsRead(client *connection.Client, req *protobuf.CS_11720) error {
	ctx := context.Background()
	if len(req.GetChatGroupIdList()) == 0 {
		if err := game.DB.ReadAllJuusTopics(ctx, client.CommanderID); err != nil {
			return err
		}
	}
	for _, id := range req.GetChatGroupIdList() {
		if err := game.DB.ReadJuusTopic(ctx, db.ReadJuusTopicParams{CommanderID: client.CommanderID, TopicID: id}); err != nil {
			return err
		}
	}
	return client.Send(&protobuf.SC_11721{Result: result(nil)})
}
