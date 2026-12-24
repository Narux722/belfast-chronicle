//go:build !core

package game

// Out-of-season packs (local, single-player). The client builds its shop
// lists from its own tables alone: ShopsProxy:GetAllShowGiftPackages and
// ChargeDiamondShopView walk pay_data_display.all and shop_template's
// gift_package rows and keep those whose time is open by the server clock
// (BaseCommodity:inTime, TimeMgr:inTime), and the "N days left" countdown is
// that same window's end (ChargeCard:updateCharge/updateGemItem). SC_16105
// only carries purchase counts, so nothing the server sends can show a pack
// that is no longer sold, or hide its countdown.
//
// What the server can do is sell them another way: "$ pack <id>" in the
// world chat (the GM console, CS_11100, gm.go) buys one of the packs listed
// in server/extra_packs.json, the packs no longer sold whose contents don't
// depend on an event. A real-money pack (pay_data_display) goes the way
// handleCharge's does (freepacks.go: its contents mailed for free, nothing
// charged); a gem pack (shop_template gift_package) costs its gems and its
// box comes by mail. Purchase limits aren't counted. The client only prints
// the GM reply to its log: the mail (and the gems going down) is what the
// player sees.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// extraPackCmd is the GM command: "$ pack <id>".
const extraPackCmd = "pack"

type extraPacksConfig struct {
	Enabled bool `json:"enabled"`
	// local: the active rotation's packs mailed once per activation
	// (rotationpacks.go)
	RotationMail bool     `json:"rotation_mail"`
	Pay          []uint32 `json:"pay_data_display"`
	Gift         []uint32 `json:"gift_package"`
}

// extraPacks reads server/extra_packs.json once, at the first command.
var extraPacks = sync.OnceValues(func() (extraPacksConfig, error) {
	var config extraPacksConfig
	raw, err := gamedata.ServerFile("extra_packs.json")
	if err != nil || raw == nil {
		return config, err
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return config, fmt.Errorf("server/extra_packs.json: %w", err)
	}
	return config, nil
})

// extraPacksOn tells whether "$ pack" buys anything.
func extraPacksOn() bool {
	config, err := extraPacks()
	return err == nil && config.Enabled
}

// itemNames are item_data_statistics names, for the gem packs' mail title.
var itemNames = sync.OnceValue(func() map[uint32]string {
	names := map[uint32]string{}
	rows, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("item_data_statistics")
	if err != nil {
		return names
	}
	for id, row := range rows {
		names[id] = row.Name
	}
	return names
})

var (
	errExtraPacksOff  error = refusal{"extra packs off (server/extra_packs.json)", resultFailed}
	errExtraPackUnset error = refusal{"pack not in server/extra_packs.json", resultFailed}
	errExtraPackEmpty error = refusal{"nothing in the pack belfast can give", resultFailed}
)

// extraPackCommand answers "$ pack <id>" (cmd "pack", arg1 the pack id);
// handled is false for any other command. gm.go's handleGMCommand calls it
// first.
func (game *Game) extraPackCommand(client *connection.Client, req *protobuf.CS_11100) (handled bool, err error) {
	if req.GetCmd() != extraPackCmd {
		return false, nil
	}
	var what string
	id, err := strconv.ParseUint(req.GetArg1(), 10, 32)
	if err != nil {
		err = errRefused
	} else {
		err = game.tx(context.Background(), client, func(tx *Tx) (err error) {
			what, err = tx.claimExtraPack(uint32(id))
			return err
		})
	}
	fields := logger.WithFields("ExtraPacks", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("pack", req.GetArg1()))
	if err != nil && !refused(err) {
		return true, err
	}
	msg := "CMD:" + extraPackCmd + " Result:ok " + what
	if err != nil {
		fields.Warn("refused: " + err.Error())
		msg = "CMD:" + extraPackCmd + " Result:" + err.Error()
	} else {
		fields.Info("bought: " + what)
	}
	return true, client.Send(&protobuf.SC_11101{Result: result(err), Msg: proto.String(msg)})
}

// claimExtraPack buys out-of-season pack id in tx: a pay_data_display pack
// as handleCharge (free, freepacks.go), a gift_package for its gems. It
// returns what it gave, for the log.
func (tx *Tx) claimExtraPack(id uint32) (string, error) {
	config, err := extraPacks()
	if err != nil {
		return "", err
	}
	if !config.Enabled {
		return "", errExtraPacksOff
	}
	switch {
	case slices.Contains(config.Pay, id):
		purchase, ok := openFreePack(id)
		if !ok {
			return "", errExtraPackEmpty
		}
		effect, err := tx.applyFreePack(purchase)
		if err != nil {
			return "", err
		}
		if effect != "" {
			effect = " (" + effect + ")"
		}
		return purchase.pack.Name + effect, nil
	case slices.Contains(config.Gift, id):
		return tx.claimGiftPackage(id)
	}
	return "", errExtraPackUnset
}

// claimGiftPackage pays a gift_package's price and mails its box.
func (tx *Tx) claimGiftPackage(id uint32) (string, error) {
	goods, ok := shopTemplate[id]
	if !ok || goods.Genre != genreGiftPackage || goods.target == 0 || goods.Num <= 0 {
		return "", errRefused
	}
	if !mailStorable(goods.Type, goods.target) {
		return "", errExtraPackEmpty
	}
	price := uint32(max(goods.ResourceNum, 0))
	if err := tx.SpendShopResource(goods.ResourceType, price); err != nil {
		return "", err
	}
	name := itemNames()[goods.target]
	if name == "" {
		name = fmt.Sprintf("Pack %d", id)
	}
	content := "Off-season pack bought with \"$ pack\" in the chat."
	if price > 0 {
		content += fmt.Sprintf(" %d gems were charged.", price)
	}
	box := &protobuf.DROPINFO{Type: proto.Uint32(goods.Type), Id: proto.Uint32(goods.target), Number: proto.Uint32(uint32(goods.Num))}
	if err := tx.SendMail(Mail{Title: name, Sender: "Shop", Content: content, Attachments: []*protobuf.DROPINFO{box}}); err != nil {
		return "", err
	}
	if price > 0 {
		// the client doesn't take the gems itself (it never asked to buy)
		rows, err := tx.ListResources(tx.ctx, tx.commanderID)
		if err != nil {
			return "", err
		}
		tx.push(&protobuf.SC_11004{ResourceList: resourceList(rows)})
	}
	return fmt.Sprintf("%s for %d of resource %d", name, price, goods.ResourceType), nil
}

// localGMCommand answers the local layer's world chat commands
// (handleGMCommand's hook): "$ pack <id>" delivers an out-of-season pack,
// "$ maps <n>" picks the rotation's event with maps (local_mapevents.go).
// It tells whether one of them was the command.
func (game *Game) localGMCommand(client *connection.Client, req *protobuf.CS_11100) (bool, error) {
	if handled, err := game.extraPackCommand(client, req); handled {
		return true, err
	}
	if handled, err := game.gmDayCommand(client, req); handled { // local_gmday.go, "$ day"
		return true, err
	}
	return game.mapEventCommand(client, req)
}

// The layer comes in through the engine's extension points.
func init() {
	chatCommandExt = (*Game).localGMCommand
}
