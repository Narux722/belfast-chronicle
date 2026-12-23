package game

// Activity builds (local): the build screen sends a limited construction's
// builds as an activity operation when the pool belongs to an activity
// (BuildShipMediator.ACT_ON_BUILD → ActivityOperationCommand, CS_11202 cmd 1:
// arg1 the count, arg2 1 to pay with the pool's build tickets), not as
// BuildShipCommand (CS_12002). On result 0 the client takes the gold and
// cubes (or the tickets, data1 of the ticket activity) itself, adds
// SC_11203.build to its queue and adds arg1 to the activity's data1; on
// result 1 it says the event has ended (activity_build_end_tip), which is
// what every such build showed before this.

import (
	"context"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// isActivityBuild is whether an activity type builds through CS_11202
// (ACTIVITY_TYPE_BUILDSHIP_1 and ACTIVITY_TYPE_NEWSERVER_BUILD, which the
// client handles the same way).
func isActivityBuild(activityType uint32) bool {
	return activityType == activityTypeBuildShip || activityType == activityTypeNewUserBuild
}

// activityTypeGrafting is ActivityConst.ACTIVITY_TYPE_GRAFTING: the week a
// limited construction's ships can still be claimed in, once it ended.
// config_id is the construction's activity.
const activityTypeGrafting = 10

// graftingOperation answers GraftingActivityOpCommand (CS_11202 cmd 2): the
// home screen offers the ship of a construction that ended with its builds
// reached and not claimed (MainUrShipReFetchSequence), and comes back to the
// same window until none is left. The counters are the construction's own, as
// the client copies them while it runs (SynGraftingActivityCommand); it
// doesn't ask before it ends.
func (game *Game) graftingOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	build, running, err := game.commanderActivity(context.Background(), client.CommanderID, config.ConfigID, time.Now())
	if err != nil {
		return err
	}
	if running || req.GetCmd() != 2 || !isActivityBuild(build.Type) {
		return game.refuseActivityOperation(client, req, config, true, errRefused)
	}
	return game.activityBuildExchange(client, build)
}

// activityBuild answers a limited construction's CS_11202 cmd 1.
func (game *Game) activityBuild(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	clock := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := errRefused
	if req.GetCmd() == 2 {
		return game.activityBuildExchange(client, config) // motor: activitybuild.go
	}
	if req.GetCmd() == 1 {
		pool, ok, poolErr := buildPoolAt(ctx, game.DB.Queries, client.CommanderID, config.ConfigID, clock)
		if poolErr != nil {
			return poolErr
		}
		if ok {
			costType := uint32(buildCostMaterials)
			if req.GetArg2() == 1 {
				costType = buildCostTicket
			}
			var started []db.Build
			err = game.tx(ctx, client, func(tx *Tx) (err error) {
				if started, err = tx.startBuilds(config.ConfigID, pool, req.GetArg1(), costType, clock); err != nil {
					return err
				}
				// the client adds arg1 to the activity's data1 (its builds)
				state, err := activityState(ctx, tx.Queries, tx.commanderID, config)
				if err != nil {
					return err
				}
				state.Data1 += req.GetArg1()
				return tx.SaveActivity(ctx, db.SaveActivityParams(state))
			})
			if err == nil {
				for _, build := range started {
					reply.Build = append(reply.Build, buildInfo(build))
				}
			}
		}
	}
	if err != nil && !refused(err) {
		return err
	}
	if err != nil {
		reply.Result = result(err)
		logger.WithFields("Activity", logger.FieldValue("act_id", config.ID), logger.FieldValue("pool", config.ConfigID),
			logger.FieldValue("count", req.GetArg1()), logger.FieldValue("ticket", req.GetArg2())).Warn("activity build refused (queue full, not enough gold/cubes/tickets, or the pool isn't open)")
	}
	return client.Send(reply)
}

// activityBuildExchanges are ship_data_create_exchange's rows keyed by a
// build activity (local, 2026-11-30): a limited banner's UR after
// exchange_request builds, up to exchange_available_times times (200 and 4
// in the official ones), and the new commander pool's ship after 40.
var activityBuildExchanges = sync.OnceValue(func() map[uint32]activityBuildExchangeRow {
	rows, err := gamedata.Table[activityBuildExchangeRow]("ship_data_create_exchange")
	if err != nil {
		logger.WithFields("Activity").Warn("ship_data_create_exchange: " + err.Error())
	}
	return rows
})

type activityBuildExchangeRow struct {
	Request   uint32   `json:"exchange_request"`
	Available uint32   `json:"exchange_available_times"`
	Ships     []uint32 `json:"exchange_ship_id"`
}

// activityBuildExchange answers BuildPoolExchangeCommand (CS_11202 cmd 2,
// motor, 2026-11-30): the build screen offers it once the activity's builds
// (data1) reach min(available, exchanges done + 1) times the request, while
// exchanges done (data2) < available (BuildShipPoolsPage
// UpdateBuildPoolExchange); on result 0 the client adds 1 to data2 and
// shows award_list. Before this every exchange was refused ("1").
func (game *Game) activityBuildExchange(client *connection.Client, config activityConfig) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{}
	row, ok := activityBuildExchanges()[config.ID]
	err := errRefused
	if ok && row.Request > 0 && len(row.Ships) > 0 {
		err = game.tx(ctx, client, func(tx *Tx) error {
			state, err := activityState(ctx, tx.Queries, tx.commanderID, config)
			if err != nil {
				return err
			}
			if state.Data2 >= row.Available || state.Data1 < min(row.Available, state.Data2+1)*row.Request {
				return errRefused
			}
			state.Data2++
			if err := tx.SaveActivity(ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
			reply.AwardList = []*protobuf.DROPINFO{dropInfo(dropTypeShip, row.Ships[0], 1)}
			return tx.grantDrops(reply.AwardList)
		})
	}
	if err != nil && !refused(err) {
		return err
	}
	reply.Result = result(err)
	logger.WithFields("Activity", logger.FieldValue("act_id", config.ID), logger.FieldValue("result", reply.GetResult())).Info("build pool exchange")
	return client.Send(reply)
}
