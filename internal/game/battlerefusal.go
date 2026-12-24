package game

// Why a battle's beginning (CS_40001) or end (CS_40003) was refused, in the
// log. The line of a refusal has the request and the result alone, and with 1
// the client shows an error and leaves the battle without its prizes: nothing
// told which battle it was, nor why.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// refusedBegin is the result of a battle not begun, with its line in the log.
func refusedBegin(client *connection.Client, req *protobuf.CS_40001, err error) *uint32 {
	logger.WithFields("Battle", logger.FieldValue("system", req.GetSystem()), logger.FieldValue("stage", req.GetData()),
		logger.FieldValue("commander", client.CommanderID)).Warn("battle refused: " + err.Error())
	return result(err)
}

// refusedEnd is the result of a battle's end not taken, with its line in the
// log.
func refusedEnd(client *connection.Client, req *protobuf.CS_40003, err error) *uint32 {
	logger.WithFields("Battle", logger.FieldValue("system", req.GetSystem()), logger.FieldValue("stage", req.GetData()),
		logger.FieldValue("score", req.GetScore()), logger.FieldValue("seconds", req.GetTotalTime()),
		logger.FieldValue("commander", client.CommanderID)).Warn("battle's end refused: " + err.Error())
	return result(err)
}

// battleRefusal is why the sortie (nil without one) has no battle against
// expedition id for the fleet of those ships, nil when it has (battleCell).
func (session *chapterSession) battleRefusal(id uint32, ships []uint32) error {
	if session == nil {
		return refusal{"no sortie", resultFailed}
	}
	group := session.fightingGroup(ships)
	if group == nil {
		return refusal{"no fleet on the map", resultFailed}
	}
	row, column := group.GetPos().GetRow(), group.GetPos().GetColumn()
	at := fmt.Sprintf("chapter %d, %d,%d: ", session.template.id, row, column)
	if cell := session.enemyAt(row, column); cell != nil {
		if cell.GetItemId() == id {
			return nil
		}
		return refusal{fmt.Sprintf("%sthe enemy there is %d", at, cell.GetItemId()), resultFailed}
	}
	beaten := func(cell *protobuf.CHAPTERCELLINFO_P13) bool {
		return cell.GetItemId() == id && cell.GetItemFlag() == cellFlagDisabled && cell.GetPos().GetRow() == row && cell.GetPos().GetColumn() == column
	}
	for _, cells := range [][]*protobuf.CHAPTERCELLINFO_P13{session.info.GetCellList(), session.info.GetAiList()} {
		for _, cell := range cells {
			if beaten(cell) {
				return refusal{at + "that enemy is beaten already", resultFailed}
			}
		}
	}
	return refusal{at + "no enemy there", resultFailed}
}
