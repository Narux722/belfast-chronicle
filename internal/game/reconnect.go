package game

import (
	"context"
	"hash/maphash"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// A game that comes back.
//
// When its connection breaks, the game keeps everything it has, connects
// again, enters with its ticket (CS_10022) and asks for its data with a
// timestamp of 1 instead of a login's 0 [client: mgr/connectionmgr.lua
// Reconnect]. It gets the login burst again, over proxies that are full. Most
// of its messages replace what the game has. The ones that add to it are sent
// without what it has already:
//   - SC_14001's room for augments (EquipmentProxy:AddSpWeaponCapacity), which
//     grew by itself at every reconnection;
//   - SC_28000's chats of the Private Quarters (Dorm3dChatProxy:CreateChat);
//   - SC_13201's daily counts of the stages and SC_26120's best scores of the
//     Arcade.
//
// What the game asks for once, when it logs in, and never when it comes back
// (LoadPlayerDataCommand: its guild, its exercise season) it is told, and the
// pushes that keep it up go on.
//
// A game that gave the connection up itself, after five tries of one request
// without an answer (DISCONNECT_TIME_OUT), doesn't ask for its data at all: it
// enters and goes on with that request. It is the one that has heard nothing
// for the longest, half a minute or more: it gets the same burst, behind the
// answer to that request.

// loginKind is which of the three a login burst goes to.
type loginKind int

const (
	loginNew     loginKind = iota // a game that just started, with nothing yet
	loginAgain                    // one that reconnected and asks for its data
	loginResumed                  // one that reconnected and doesn't
)

// returning is what the server remembers of a commander's game from one
// connection to the next. It starts over with each login.
type returning struct {
	season    bool   // it has its exercise season (CS_18001)
	dayTold   uint64 // the requests it had made when a midnight was told to it, 0 for none
	dayMissed bool   // it made no request after that midnight: it may not have heard
	left      bool   // its connection closed, and guild is of that moment
	guild     guildAsLeft
}

// guildAsLeft is the guild a commander was in when its connection closed: its
// id, 0 for none, and a digest of each member.
type guildAsLeft struct {
	id      uint32
	members map[uint32]uint64
}

var memberSeed = maphash.MakeSeed()

// memberDigest tells whether a member changed: all of it but when it was last
// online.
func memberDigest(member *protobuf.MEMBER_INFO) uint64 {
	member = proto.Clone(member).(*protobuf.MEMBER_INFO)
	member.Online, member.PreOnlineTime = nil, nil
	content, err := proto.MarshalOptions{Deterministic: true, AllowPartial: true}.Marshal(member)
	if err != nil {
		return 0
	}
	return maphash.Bytes(memberSeed, content)
}

// comingBack is what a game that comes back may have missed.
type comingBack struct {
	missedDay bool // a midnight
	season    bool // it has its exercise season to bring up to date
	known     bool // guild is known
	guild     guildAsLeft
}

// game is the commander's entry, made if needed. The caller holds the lock.
func (o *online) game(id uint32) *returning {
	if o.games == nil {
		o.games = map[uint32]*returning{}
	}
	if o.games[id] == nil {
		o.games[id] = &returning{}
	}
	return o.games[id]
}

// hasSeason notes that the commander's game got its exercise season.
func (o *online) hasSeason(id uint32) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.game(id).season = true
}

// toldDay notes that a midnight is being told to client.
func (o *online) toldDay(client *connection.Client) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.game(client.CommanderID).dayTold = client.Requests()
}

// leftBehind notes, as the commander's connection closes, what its next one
// has to know.
func (game *Game) leftBehind(ctx context.Context, client *connection.Client, id uint32) {
	member, inGuild, err := guildMembership(ctx, game.DB.Queries, id)
	guild := guildAsLeft{id: member.GuildID}
	if inGuild {
		var info *protobuf.GUILD_INFO
		if info, err = game.guildInfo(ctx, game.DB.Queries, member.GuildID); err == nil {
			guild.members = make(map[uint32]uint64, len(info.Member))
			for _, member := range info.Member {
				guild.members[member.GetId()] = memberDigest(member)
			}
		}
	}
	game.online.leave(id, client.Requests(), guild, err == nil)
}

// leave notes that a game that had made that many requests is gone, and its
// guild if it is known.
func (o *online) leave(id uint32, requests uint64, guild guildAsLeft, known bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	was := o.game(id)
	was.dayMissed = was.dayMissed || was.dayTold != 0 && was.dayTold == requests
	was.dayTold, was.guild, was.left = 0, guild, known
}

// comeBack takes what the commander's last connection left for this one. A
// server that started in between knows nothing: the season is told, as every
// game asks for it, and the guild taken as unchanged.
func (o *online) comeBack(commander db.Commander, kind loginKind, now time.Time) comingBack {
	o.mu.Lock()
	defer o.mu.Unlock()
	was := o.games[commander.ID]
	if kind == loginNew {
		delete(o.games, commander.ID)
		return comingBack{}
	}
	back := comingBack{season: true, missedDay: commander.LastOnline < startOfDay(now).Unix()}
	if was != nil {
		back.season, back.known, back.guild = was.season, was.left, was.guild
		back.missedDay = back.missedDay || was.dayMissed
		was.dayMissed, was.left, was.guild = false, false, guildAsLeft{}
	}
	return back
}

// Resuming is next plus what a game that comes back needs:
//   - the login burst when it didn't ask for its data, behind the answer to
//     its first request, whichever it is (a ping, when nothing else was going
//     on);
//   - the request it was waiting for when its connection broke, if the server
//     had done it, answered and not done again (connection/left.go).
func (game *Game) Resuming(next connection.Dispatcher) connection.Dispatcher {
	return func(client *connection.Client, id int, payload []byte) error {
		if slices.Contains(ofItsConnection, id) {
			client.Carry(nil)
		}
		again, waiting := client.AnsweredBefore(id, payload)
		if waiting {
			return nil
		}
		if !again {
			if err := next(client, id, payload); err != nil {
				return err
			}
			client.RefusedNow()
		}
		if client.Loaded || client.CommanderID == 0 || slices.Contains(beforeLoading, id) {
			return nil
		}
		return game.load(client, loginResumed)
	}
}

// loadLater answers a game that asks for its data with a request pending from
// its last connection, which it sends right behind. It gets the answer first,
// over what it had when it made the request, as it would have had it: over data
// that has it already it would count twice, or take away what is gone. The
// data goes behind that answer (Resuming), or on its own in a moment when
// nothing was pending after all.
func (game *Game) loadLater(client *connection.Client) error {
	asked := client.Requests()
	time.AfterFunc(loadLaterWait, func() {
		_ = client.Run(func(client *connection.Client) error { // it fails for a client that is gone
			if client.Loaded || client.Requests() != asked {
				return nil
			}
			return game.load(client, loginResumed)
		})
	})
	ships, err := game.DB.ListShipsByCommander(context.Background(), client.CommanderID)
	if err != nil {
		return err
	}
	return client.Send(loaded(time.Now(), len(ships)))
}

// loadLaterWait is how long a request that may be pending is waited for. The
// game sends it as soon as it gets SC_11002.
const loadLaterWait = 3 * time.Second

// loaded is SC_11002, the answer to CS_11001: everything is there.
func loaded(now time.Time, ships int) *protobuf.SC_11002 {
	return &protobuf.SC_11002{
		Timestamp:               proto.Uint32(uint32(now.Unix())),
		Monday_0OclockTimestamp: proto.Uint32(uint32(mondayReference())),
		ShipCount:               proto.Uint32(uint32(ships)),
	}
}

// ofItsConnection are the requests that put the commander somewhere for as
// long as its connection lasts, an island: on another one they are done.
var ofItsConnection = []int{21202, 21208, 21230}

// beforeLoading are the requests of a login: the ones that give the connection
// its commander, the ticket's and the new commander's, and CS_11001.
var beforeLoading = []int{10022, 10024, 11001}

// missedDay tells a game of a midnight it wasn't there for (newDay): the
// missions that start over with a day or a week are taken from it, finished
// ones included, and the ones running now handed out. The burst that follows
// carries the rest.
func (game *Game) missedDay(l *login, send func(proto.Message) error) error {
	volatile := map[uint32]bool{}
	for _, id := range dailyTasks.ids {
		volatile[id] = true
	}
	for id, config := range taskConfigs {
		if config.Type == taskTypeNewWeekly {
			volatile[id] = true
		}
	}
	for _, config := range openActivities(l.now) {
		if config.Type == activityTypeRandomDailyTask {
			for _, id := range randomDailyPools()[config.ID] {
				volatile[id] = true
			}
		}
	}
	activities, err := commanderTaskActivities(l.ctx, l.queries, l.commander.ID, l.now)
	if err != nil {
		return err
	}
	for _, activity := range activities {
		for _, task := range activity.tasks {
			if kind := taskConfigs[task.taskID].Type; kind == taskTypeEventDaily || kind == taskTypeEventWeekly {
				volatile[task.taskID] = true
			}
		}
	}
	tasks, err := l.queries.ListTasks(l.ctx, l.commander.ID)
	if err != nil {
		return err
	}
	added := &protobuf.SC_20003{}
	for _, task := range tasks {
		if volatile[task.TaskID] {
			added.Info = append(added.Info, &protobuf.TASK_ADD{Id: proto.Uint32(task.TaskID), Progress: proto.Uint32(task.Progress), AcceptTime: proto.Uint32(task.AcceptTime)})
		}
	}
	if err := send(&protobuf.SC_20004{IdList: sortedKeys(volatile)}); err != nil {
		return err
	}
	return send(added)
}

// tellReturning tells a game that comes back what its login burst doesn't
// carry, behind it.
func (game *Game) tellReturning(client *connection.Client, l *login, back comingBack) error {
	if back.missedDay {
		// the day changed: the game runs its own part at once (newDay)
		if err := client.PushAfterReply(&protobuf.SC_20015{Time: proto.Uint32(uint32(startOfDay(l.now).Unix()))}); err != nil {
			return err
		}
		game.online.toldDay(client) // this connection may drop before it hears it, too
	}
	if back.season {
		standing, err := game.exerciseStanding(l.ctx, l.commander.ID, l.now)
		if err != nil {
			return err
		}
		if err := client.PushAfterReply(standing); err != nil {
			return err
		}
		game.online.hasSeason(l.commander.ID)
		exerciseInfoSentExt(game, client, &protobuf.SC_18002{Score: standing.Score, Rank: standing.Rank, TargetList: standing.TargetList})
	}
	return game.tellGuildAgain(client, l, back)
}

// tellPlayerAgain sends the commander once more, behind the chat room a game
// that comes back asks for. It asks as soon as it has its data, takes the
// player it had then, and puts it back when the answer comes [client:
// changechatroomcommand.lua]: what changed in between, the gold of a request
// that was waiting among it, was undone in the game until the next login.
func (game *Game) tellPlayerAgain(ctx context.Context, client *connection.Client, commander db.Commander) error {
	ships, err := game.DB.ListShipsByCommander(ctx, commander.ID)
	if err != nil {
		return err
	}
	player, err := game.playerInfo(ctx, commander, ships)
	if err != nil {
		return err
	}
	if err := client.PushAfterReply(player); err != nil {
		return err
	}
	buffs, err := playerBuffInfo(ctx, game.DB.Queries, commander.ID, time.Now())
	if err != nil {
		return err
	}
	return client.PushAfterReply(buffs)
}

// tellGuildAgain brings the guild of a game that comes back up to date. The
// whole guild (SC_60000) is only for a game that has none: over one it has,
// it takes away what the game asked for apart (GuildProxy:updateGuild), and a
// member (SC_60031) its fleet of the operations: only the ones that changed go.
func (game *Game) tellGuildAgain(client *connection.Client, l *login, back comingBack) error {
	member, inGuild, err := guildMembership(l.ctx, l.queries, l.commander.ID)
	if err != nil {
		return err
	}
	changed := back.known && back.guild.id != member.GuildID // 0 out of one
	if changed && back.guild.id != 0 {
		if err := client.PushAfterReply(noGuild()); err != nil {
			return err
		}
	}
	if !inGuild {
		return nil
	}
	info, err := game.guildInfo(l.ctx, l.queries, member.GuildID)
	if err != nil {
		return err
	}
	guildClientSeenExt(client) // an extension point (motor_ext.go)
	if changed {
		return client.PushAfterReply(&protobuf.SC_60000{Guild: info})
	}
	if err := client.PushAfterReply(&protobuf.SC_60030{Guild: info.Base}); err != nil {
		return err
	}
	update := &protobuf.SC_60031{}
	left := back.guild.members
	for _, member := range info.Member {
		if was, known := left[member.GetId()]; back.known && (!known || was != memberDigest(member)) {
			update.MemberList = append(update.MemberList, member)
		}
		delete(left, member.GetId())
	}
	for _, id := range sortedKeys(left) { // no longer in it: a duty of 0 takes it away
		update.MemberList = append(update.MemberList, &protobuf.MEMBER_INFO{Id: proto.Uint32(id)})
	}
	if len(update.MemberList) == 0 {
		return nil
	}
	return client.PushAfterReply(update)
}
