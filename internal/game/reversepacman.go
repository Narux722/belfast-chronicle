package game

// Reverse Pac-Man (activity type 137, REVERSE_PACMAN): r13's
// 51131, "A Slightly Paranormal State of Affairs". The chase is played in
// the client; the server keeps the progress, charges and pays what the
// tables say.
//
// What the client fixes [cliente: controller/command/reversepacman/*;
// model/vo/activityvos/reversepacmanactivity.lua (a VirtualBagActivity);
// view/activity/reversepacman/reversepacmantools.lua, technology/hr/
// reversepacmantechnologyhrview.lua; model/vo/drop.lua; activity_chasing_level
// and _character; the activity's config_client]:
//   - data1KeyValueList[1] is the event's items (the activity's virtual bag),
//     [2] each level's best time, [3] each hired role's favorability;
//   - CS_11202 cmd 1 hires arg1 (a role of chasing_char, its unlock story
//     seen): the client takes need [item, count] off the bag and adds
//     love_point; cmd 2 gives arg1 a gift (arg2 giftItemID): one gift off,
//     favorability + 1; cmd 3 passes level arg1 in arg2 seconds
//     (UpdatePassStage keeps the best time) and shows award_list; cmd 4 adds
//     1 favorability (a level-up story's option); favorability stops at
//     love_level's last value;
//   - the items (virtual_type 103, link_id the activity: the invitation
//     letter, the gift, the skills) are no type the client's Drop adds to
//     the bag: the server keeps them there and sends the activity again
//     (SC_11201) after the reply that gave them.

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeReversePacman = 137 // ACTIVITY_TYPE_REVERSE_PACMAN

	pacmanStageList        = 2 // data1KeyValueList[2]: level -> best time
	pacmanFavorabilityList = 3 // data1KeyValueList[3]: role -> favorability
	vitemTypeActivityPT    = 103
)

var (
	errPacmanRole  = refusal{"not a role of the page, locked, hired already or not hired", resultFailed}
	errPacmanTop   = refusal{"favorability at its top", resultFailed}
	errPacmanLevel = refusal{"not a level, not open yet or no time", resultFailed}
	errPacmanGift  = refusal{"not the page's gift item", resultFailed}
)

// activity_chasing_character row
type pacmanRole struct {
	Need          []uint32   `json:"need"` // [item, count]
	LovePoint     uint32     `json:"love_point"`
	LoveLevel     [][]uint32 `json:"love_level"` // [level, favorability]
	UnlockStoryID uint32     `json:"unlock_story_id"`
}

// activity_chasing_level row
type pacmanLevel struct {
	FirstClearReward [][]uint32        `json:"first_clear_reward"`
	UnlockDate       []json.RawMessage `json:"unlock_date"` // [[[y,m,d],[h,m,s]]]
}

// the page's config_client
type pacmanPage struct {
	ChasingChar     []uint32 `json:"chasing_char"`
	GiftItemID      uint32   `json:"giftItemID"`
	InterviewItemID uint32   `json:"interviewItemID"`
}

var pacmanTables = sync.OnceValues(func() (struct {
	roles  map[uint32]pacmanRole
	levels map[uint32]pacmanLevel
	pages  map[uint32]pacmanPage
	items  map[uint32]uint32 // virtual_type 103 items of a type 137 page, by page
}, error) {
	var tables struct {
		roles  map[uint32]pacmanRole
		levels map[uint32]pacmanLevel
		pages  map[uint32]pacmanPage
		items  map[uint32]uint32
	}
	var err error
	if tables.roles, err = gamedata.Table[pacmanRole]("activity_chasing_character"); err != nil {
		return tables, err
	}
	if tables.levels, err = gamedata.Table[pacmanLevel]("activity_chasing_level"); err != nil {
		return tables, err
	}
	templates, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		return tables, err
	}
	tables.pages = map[uint32]pacmanPage{}
	for id, row := range templates {
		if row.Type != activityTypeReversePacman {
			continue
		}
		var page pacmanPage
		_ = json.Unmarshal(row.ConfigClient, &page)
		tables.pages[id] = page
	}
	vitems, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return tables, err
	}
	tables.items = map[uint32]uint32{}
	for id, row := range vitems {
		if _, ok := tables.pages[row.LinkID]; ok && row.VirtualType == vitemTypeActivityPT {
			tables.items[id] = row.LinkID
		}
	}
	return tables, nil
})

// pacmanItems are the Reverse Pac-Man pages' items, by page.
func pacmanItems() map[uint32]uint32 {
	tables, _ := pacmanTables()
	return tables.items
}

// maxFavorability is love_level's last value.
func (role pacmanRole) maxFavorability() uint32 {
	if len(role.LoveLevel) == 0 || len(role.LoveLevel[len(role.LoveLevel)-1]) < 2 {
		return 0
	}
	return role.LoveLevel[len(role.LoveLevel)-1][1]
}

// open is whether a level's unlock_date has passed (IsUnlockStage).
func (level pacmanLevel) open(now time.Time) bool {
	if len(level.UnlockDate) == 0 {
		return false
	}
	var at [2][3]int
	if json.Unmarshal(level.UnlockDate[0], &at) != nil {
		return false
	}
	date := time.Date(at[0][0], time.Month(at[0][1]), at[0][2], at[1][0], at[1][1], at[1][2], 0, gamedata.Zone())
	return !now.Before(date)
}

// pacmanInfo is the page as the client reads it: its three key-value lists.
func pacmanInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Date1KeyValueList = nil
	for _, key := range []uint32{virtualBagList, pacmanStageList, pacmanFavorabilityList} {
		info.Date1KeyValueList = append(info.Date1KeyValueList, &protobuf.KEYVALUELIST_P11{Key: proto.Uint32(key), ValueList: lists[key]})
	}
}

// addPacmanItem keeps a page's item in its bag and sends the page again
// after the reply; with the page closed it stays a virtual item, as before.
func (tx *Tx) addPacmanItem(item, count uint32, now time.Time) error {
	config, open := openActivity(pacmanItems()[item], now)
	if !open {
		return tx.AddVirtualItem(item, count)
	}
	if err := tx.addActivityItem(config.ID, item, count); err != nil {
		return err
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	info := activityInfo(config, state, stop, nil)
	pacmanInfo(info, lists[config.ID])
	tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: info})
	return nil
}

// pacmanOperation is the page's CS_11202.
func (game *Game) pacmanOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		drops, err := tx.operatePacman(config, req.GetCmd(), req.GetArg1(), req.GetArg2(), time.Now())
		if err != nil {
			return err
		}
		tx.questStateChanged() // motor: the minigame's tasks, 434 and 436 (questmore.go)
		reply.AwardList = drops
		return tx.grantDrops(drops)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// operatePacman runs a page command: the drops it gives.
func (tx *Tx) operatePacman(config activityConfig, cmd, arg1, arg2 uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	tables, err := pacmanTables()
	if err != nil {
		return nil, err
	}
	page := tables.pages[config.ID]
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	value := func(list, key uint32) (uint32, bool) {
		for _, entry := range lists[config.ID][list] {
			if entry.GetKey() == key {
				return entry.GetValue(), true
			}
		}
		return 0, false
	}
	setFavorability := func(role, add uint32) error {
		current, _ := value(pacmanFavorabilityList, role)
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, pacmanFavorabilityList, role, current+add)
	}
	switch cmd {
	case 1: // hire
		role, ok := tables.roles[arg1]
		if _, hired := value(pacmanFavorabilityList, arg1); !ok || hired || !slices.Contains(page.ChasingChar, arg1) {
			return nil, errPacmanRole
		}
		if role.UnlockStoryID != 0 {
			seen, err := tx.ListStories(tx.ctx, tx.commanderID)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(seen, role.UnlockStoryID) {
				return nil, errPacmanRole
			}
		}
		if len(role.Need) >= 2 {
			if err := tx.spendActivityItem(config.ID, role.Need[0], role.Need[1]); err != nil {
				return nil, err
			}
		}
		return nil, setFavorability(arg1, role.LovePoint)
	case 2, 4: // a gift, a story's option
		role := tables.roles[arg1]
		current, hired := value(pacmanFavorabilityList, arg1)
		if !hired {
			return nil, errPacmanRole
		}
		if current >= role.maxFavorability() {
			return nil, errPacmanTop
		}
		if cmd == 2 {
			if arg2 != page.GiftItemID || page.GiftItemID == 0 {
				return nil, errPacmanGift
			}
			if err := tx.spendActivityItem(config.ID, page.GiftItemID, 1); err != nil {
				return nil, err
			}
		}
		return nil, setFavorability(arg1, 1)
	case 3: // a level passed in arg2 seconds
		level, ok := tables.levels[arg1]
		if !ok || !level.open(now) || arg2 == 0 {
			return nil, errPacmanLevel
		}
		best, passed := value(pacmanStageList, arg1)
		if !passed || best == 0 || arg2 < best {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, pacmanStageList, arg1, arg2); err != nil {
				return nil, err
			}
		}
		if passed && best != 0 {
			return nil, nil
		}
		return configDrops(level.FirstClearReward), nil
	}
	return nil, errActivityUnhandled
}
