package game

// How many commissions can run at once (SC_13002 max_team). The client takes
// max_team as it comes (EventProxy.maxFleetNums) and labels each locked slot
// with the chapter whose collection_team is that slot's number
// (CommissionInfoEventItem:GetChapterByCount): chapter_template gives 2 to
// chapters 1-1 to 2-3, 3 from 2-4 and 4 from 3-4. The JP wiki (委託一覧,
// 同時委託可能数) has the same: two teams when commissions open, the third
// on clearing 2-4 and the fourth on clearing 3-4. user_level max_collection,
// which grows with the commander's level, is not read by the client.

import (
	"context"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// commissionBaseTeams are the teams commissions open with.
const commissionBaseTeams = 2

// chapterCommissionTeams is chapter_template collection_team by chapter.
var chapterCommissionTeams = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		CollectionTeam uint32 `json:"collection_team"`
	}]("chapter_template")
	teams := map[uint32]uint32{}
	if err != nil {
		logger.WithFields("Commissions").Warn("chapter_template: " + err.Error())
		return teams
	}
	for id, row := range rows {
		if row.CollectionTeam > 0 {
			teams[id] = row.CollectionTeam
		}
	}
	return teams
})

// commissionTeams is how many commissions the commander can run at once:
// the base teams, or the highest collection_team of a cleared chapter.
func commissionTeams(ctx context.Context, queries *db.Queries, commanderID uint32) (uint32, error) {
	rows, err := queries.ListChapterProgress(ctx, commanderID)
	if err != nil {
		return 0, err
	}
	teams := uint32(commissionBaseTeams)
	for _, row := range rows {
		if row.Progress >= 100 {
			teams = max(teams, chapterCommissionTeams()[row.ChapterID])
		}
	}
	return teams, nil
}

// pushCommissionTeams tells the client the new team count when clearing
// chapter opens one, before the clear is saved: the commissions again
// (SC_13002), the client's only source of max_team.
func (tx *Tx) pushCommissionTeams(chapterID uint32) error {
	opens := chapterCommissionTeams()[chapterID]
	teams, err := commissionTeams(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil || opens <= teams {
		return err
	}
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	list, err := commissionList(tx.ctx, tx.Queries, tx.commanderID, commander.Level)
	if err != nil {
		return err
	}
	list.MaxTeam = proto.Uint32(opens)
	tx.push(list)
	return nil
}
