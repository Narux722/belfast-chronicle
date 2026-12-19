package game

import (
	"context"
	"slices"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// dropTypeCG is DROP_TYPE_CG (const.lua, clients from 9.4.85 on): a
// ship_skin_illustration row, a full-screen illustration of a ship the
// main screen can show instead of the secretary. The client only buys it
// with a pay_data_display pack (CgSkin, ChargeSuccessCommand adds the
// pack's CG ids to Player.cgList); its drop pipeline has no case for the
// type, so it is never mailed nor listed in a reply's drops.
const dropTypeCG = 34

// cgIllustration is a ship_skin_illustration row; only the id matters here.
type cgIllustration struct {
	ID     uint32 `json:"id"`
	ShipID uint32 `json:"ship_id"`
	PayID  uint32 `json:"pay_id"`
}

var cgIllustrations map[uint32]cgIllustration

func loadCgIllustrationData() error {
	return gamedata.Load("ship_skin_illustration", &cgIllustrations)()
}

// addCgIllustration gives the commander a CG illustration; one already owned
// stays as it is. An id the tables don't have is logged and skipped, as an
// unknown drop is.
func (tx *Tx) addCgIllustration(id uint32) error {
	if _, ok := cgIllustrations[id]; !ok {
		logger.WithFields("Drops", logger.FieldValue("type", dropTypeCG), logger.FieldValue("id", id)).Warn("CG illustration not in ship_skin_illustration")
		return nil
	}
	state, err := tx.GetCgIllustrations(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	if slices.Contains(state.Owned, id) {
		return nil
	}
	state.Owned = append(state.Owned, id)
	return tx.SetCgIllustrations(tx.ctx, tx.commanderID, state)
}

// cgLogin is SC_11003.illus: Player.Ctor reads only its first entry, id as
// the CG shown (cgCharacter, 0 for none) and illus_list as the ones owned
// (cgList). Nothing is sent while the commander has none.
func cgLogin(ctx context.Context, queries *db.Queries, commanderID uint32) ([]*protobuf.SKIN_ILLUS, error) {
	state, err := queries.GetCgIllustrations(ctx, commanderID)
	if err != nil || (state.Shown == 0 && len(state.Owned) == 0) {
		return nil, err
	}
	return []*protobuf.SKIN_ILLUS{{Id: proto.Uint32(state.Shown), IllusList: state.Owned}}, nil
}

// handleChangeCgPainting answers ChangeCgPaintingCommand (net/protocol/p11_pb
// cs_11036): the CG collection shows a CG on the main screen. The client only
// offers the ones it owns (CgPaintingCollectionScene, Player:ExistCgId) and
// sets cgCharacter after a 0; 0 shows the secretary again.
func (game *Game) handleChangeCgPainting(client *connection.Client, req *protobuf.CS_11036) error {
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		state, err := tx.GetCgIllustrations(tx.ctx, tx.commanderID)
		if err != nil {
			return err
		}
		if req.GetId() != 0 && !slices.Contains(state.Owned, req.GetId()) {
			return errRefused
		}
		state.Shown = req.GetId()
		return tx.SetCgIllustrations(tx.ctx, tx.commanderID, state)
	})
	if err != nil && !refused(err) {
		return err
	}
	return client.Send(&protobuf.SC_11037{Result: result(err)})
}
