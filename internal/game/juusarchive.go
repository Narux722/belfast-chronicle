package game

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// The posts the client keeps itself. A Juustagram post starts as server
// content (activity_ins_template is_active 1: Instagram:InitByServer, see
// juusPosts); a later client version takes it in (is_active 0:
// InitByConfig) with its text, picture, comments and times in its tables
// (the _persist fields, activity_ins_language, activity_ins_npc_template).
// Of these the client only asks the server for what is the commander's: that
// they have the post, its likes, whether they read it, the comments they can
// pick from and the one they picked with its answers (player_discuss).
//
// The tables name both, by the number of the post's text (message_persist
// "ins_<text>", not always the post's id): the options are
// activity_ins_language's ins_op_<text>_<discuss>_<option>, and the answers
// activity_ins_npc_template's rows whose text is op_reply_<text>_*_*. An
// answer to another answer hangs from its npc_reply_persist; the ones left
// answer the options in order, one each, for every post of the client.

// juusPostConfig is an activity_ins_template row.
type juusPostConfig struct {
	Type    uint32          `json:"type"`
	Active  uint32          `json:"is_active"`
	Message string          `json:"message_persist"`
	Time    json.RawMessage `json:"time"`
	Persist json.RawMessage `json:"time_persist"`
	Picture string          `json:"picture_persist"`
	OAPic   string          `json:"oalist_pic_persist"`
}

// posted is when the post came out: the time the client shows for the ones
// it keeps, else when it asks for it.
func (config juusPostConfig) posted() (time.Time, bool) {
	if at, ok := gamedata.ConfigTime(config.Persist); ok {
		return at, true
	}
	return gamedata.ConfigTime(config.Time)
}

// juusNPCConfig is an activity_ins_npc_template row: a comment or an answer.
type juusNPCConfig struct {
	Message string          `json:"message_persist"`
	Replies json.RawMessage `json:"npc_reply_persist"`
}

var (
	juusPostConfigs map[uint32]juusPostConfig
	// juusTexts are activity_ins_language's texts, by key
	juusTexts map[string]string
)

var (
	juusOptionKey = regexp.MustCompile(`^ins_op_(\d+)_(\d+)_(\d+)$`)
	juusAnswerKey = regexp.MustCompile(`^op_reply_(\d+)_(\d+)_(\d+)$`)
)

// juusKeyed is something a text key numbers: the text's number, then its
// place among the others.
type juusKeyed struct {
	place [2]uint64
	text  string
	npc   uint32
}

// juusKey is a key's text number and place by pattern, ok false for another
// key.
func juusKey(pattern *regexp.Regexp, key string) (text uint64, place [2]uint64, ok bool) {
	match := pattern.FindStringSubmatch(key)
	if match == nil {
		return 0, place, false
	}
	text, _ = strconv.ParseUint(match[1], 10, 32)
	place[0], _ = strconv.ParseUint(match[2], 10, 32)
	place[1], _ = strconv.ParseUint(match[3], 10, 32)
	return text, place, true
}

func sortJuusKeyed(list []juusKeyed) {
	slices.SortFunc(list, func(a, b juusKeyed) int {
		return cmp.Or(cmp.Compare(a.place[0], b.place[0]), cmp.Compare(a.place[1], b.place[1]))
	})
}

// loadJuusArchive builds juusPosts and juusOptionReplies for the posts the
// client keeps. A region whose data lacks the two tables has none.
func loadJuusArchive() error {
	juusTexts = map[string]string{}
	var npcs map[uint32]juusNPCConfig
	var texts map[string]struct {
		Value string `json:"value"`
	}
	on, err := gamedata.Feature(
		gamedata.Load("activity_ins_npc_template", &npcs),
		func() (err error) {
			texts, err = gamedata.NamedTable[struct {
				Value string `json:"value"`
			}]("activity_ins_language")
			return err
		},
	)
	if err != nil || !on {
		return err
	}
	for key, text := range texts {
		juusTexts[key] = text.Value
	}
	juusTextsExt(juusTexts) // motor: an extension point (motor_ext.go)

	nested := map[uint32]bool{}
	for _, npc := range npcs {
		for _, id := range gamedata.IDs(npc.Replies) {
			nested[id] = true
		}
	}
	options, answers := map[uint64][]juusKeyed{}, map[uint64][]juusKeyed{}
	for key, text := range juusTexts {
		if number, place, ok := juusKey(juusOptionKey, key); ok && text != "" {
			options[number] = append(options[number], juusKeyed{place: place, text: text})
		}
	}
	for id, npc := range npcs {
		if number, place, ok := juusKey(juusAnswerKey, npc.Message); ok && !nested[id] {
			answers[number] = append(answers[number], juusKeyed{place: place, npc: id})
		}
	}
	if juusOptionReplies == nil {
		juusOptionReplies = map[uint32]map[uint32][]juusReply{}
	}
	for id, config := range juusPostConfigs {
		number, err := strconv.ParseUint(strings.TrimPrefix(config.Message, "ins_"), 10, 32)
		if config.Active != 0 || err != nil {
			continue
		}
		sortJuusKeyed(options[number])
		sortJuusKeyed(answers[number])
		discuss := &protobuf.INS_PLAYER{Id: proto.Uint32(id), Time: proto.Uint32(0), Text: proto.String("")}
		replies := map[uint32][]juusReply{}
		for i, option := range options[number] {
			// the table writes a quote as \", the official server sends it plain
			discuss.TextList = append(discuss.TextList, strings.TrimSpace(strings.ReplaceAll(option.text, `\"`, `"`)))
			if i < len(answers[number]) {
				replies[uint32(i)+1] = []juusReply{{ID: answers[number][i].npc}}
			}
		}
		juusOptionReplies[id] = replies
		juusPosts[id] = &protobuf.INS_MESSAGE{
			Id: proto.Uint32(id), Time: proto.Uint32(0), Text: proto.String(""), PlayerDiscuss: []*protobuf.INS_PLAYER{discuss},
			Good: proto.Uint32(juusArchiveLikes(id)), IsGood: proto.Uint32(0), IsRead: proto.Uint32(0),
		}
	}
	return nil
}

// juusArchiveLikes is how many likes a post of the archive shows. No source
// tells the official counts; the captured ones go from 900 to 1,700 a few
// weeks after the post (the client writes 999+ from a thousand on): a number
// of that range, always the same for a post.
func juusArchiveLikes(id uint32) uint32 { return 800 + id*7919%900 }
