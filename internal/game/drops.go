package game

import (
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// DROP_TYPE_* (const.lua): what a reward's id refers to.
const (
	dropTypeResource  = 1 // player_resource
	dropTypeItem      = 2 // item_data_statistics
	dropTypeEquip     = 3 // equip_data_statistics
	dropTypeShip      = 4 // ship_data_template
	dropTypeFurniture = 5 // furniture_data_template
	dropTypeSkin      = 7 // ship_skin_template, for good
	dropTypeVItem     = 8 // item_virtual_data_statistics
	// motor: what a prize does instead of what it adds, number what it does it
	// to (id 3: the lent ship of that id is the commander's own, npcloans.go)
	dropTypeOperation = 10 // DROP_TYPE_OPERATION
	// ship_skin_template, number the seconds it lasts
	dropTypeSkinTimeLimit = 23
	dropTypeMeowfficer    = 25 // DROP_TYPE_COMMANDER_CAT, commander_data_template
)

// grantDrops stores rewards: resources, bag items, equipment, ships (with
// their default equipment, skills and archive entry, pushed in SC_12042), and
// backyard furniture, virtual items (the Specialized Core is stored as its
// link item, the passes' points as their running pass's data1, the Handover
// Permits by expiry, the META Showdown coordinates with their daily caps,
// the rest as virtual item counters), META Sync Points (by group) and ship
// skins (for good or for a time, as the client adds them: Drop's
// DROP_TYPE_SKIN and DROP_TYPE_SKIN_TIMELIMIT cases, model/vo/drop.lua),
// gear skins (the gear skin box) and meowfficers (grantMeowfficers, pushed
// in SC_25039), the Private Quarters' furniture, gifts and outfits,
// Atelier materials, augment modules (pushed in SC_14200),
// activities' own items (in their virtual bag), the island's rewards
// (addIslandDrops), recording the task progress
// they cause. Frames, emojis...
// have no storage yet and are only logged.
func (tx *Tx) grantDrops(drops []*protobuf.DROPINFO) error {
	// motor: randomskins.go, a random skin box opens into a skin (or gems)
	drops, err := tx.openRandomSkins(drops)
	if err != nil {
		return err
	}
	var cats []*protobuf.COMMANDERINFO
	var island []*protobuf.DROPINFO
	for _, entry := range drops {
		holdPrize(entry, time.Now())                      // motor: an item that isn't one of the bag, as what it is (mysterydrops.go)
		if err := tx.keepsakeInstead(entry); err != nil { // motor: a retrofit item had already (keepsakes.go)
			return err // motor: idem
		} // motor: idem
		kind, id, count := entry.GetType(), entry.GetId(), entry.GetNumber()
		switch {
		case isIslandDrop(kind):
			// the island's own rewards (addIslandDrops)
			island = append(island, entry)
		case kind == dropTypeResource && materialResources()[id] != 0:
			// motor: a building's material, kept with its page (buildingbuff.go)
			if err := tx.addMaterialResource(id, count, time.Now()); err != nil {
				return err
			}
		case kind == dropTypeResource:
			if err := tx.AddResource(id, count); err != nil {
				return err
			}
			// motor: a resource PT counts on its page (eventpt.go)
			if err := tx.creditResourcePT(id, count); err != nil {
				return err
			}
		case kind == dropTypeItem:
			if err := tx.AddItem(id, count); err != nil {
				return err
			}
		case kind == dropTypeLoveLetter: // motor: a Valentine gift, count its ship group (valentinemail.go)
			if err := tx.addLoveLetterGift(id, count); err != nil {
				return err
			}
		case kind == dropTypeEquip:
			if capped, err := tx.grantLimitedEquip(entry, id, count); capped || err != nil { // motor: the capped gear (equiplimit.go)
				if err != nil {
					return err
				}
				continue
			}
			if err := tx.AddEquipment(id, count); err != nil {
				return err
			}
		case kind == dropTypeShip:
			count, err := tx.lentShipDrop(entry) // motor: a ship lent by its event becomes the commander's own (npcloans.go)
			if err != nil {
				return err
			}
			for range count {
				// motor: passes' PT, META duplicates, event build tickets
				// motor: metaduplicates.go, a META ship owned already turns
				// into its crystals (as the client shows it)
				if crystal, dup, err := tx.metaDuplicateDrop(id); err != nil {
					return err
				} else if dup {
					if err := tx.AddItem(crystal.GetId(), crystal.GetNumber()); err != nil {
						return err
					}
					continue
				}
				ship, err := tx.AddShip(id)
				if err != nil {
					return err
				}
				tx.newShips = append(tx.newShips, ship)
			}
		case kind == dropTypeFurniture:
			if err := tx.noteFurnitureTime(id, time.Now()); err != nil { // motor: furnituretimes.go
				return err
			}
			if err := tx.AddFurniture(tx.ctx, db.AddFurnitureParams{CommanderID: tx.commanderID, FurnitureID: id, Count: count}); err != nil {
				return err
			}
		case kind == dropTypeSkin:
			if err := tx.AddSkin(id); err != nil {
				return err
			}
		case kind == dropTypeEquipSkin:
			if err := tx.AddEquipSkin(id, count); err != nil {
				return err
			}
		case kind == dropTypeSkinTimeLimit:
			if err := tx.AddTimedSkin(id, int64(count), time.Now()); err != nil {
				return err
			}
		case kind == dropTypeVItem && id == vitemSpecializedCore:
			// stored as its link item, which tasks count as obtained
			// motor: capped by the month's urpt_chapter_max as the client caps it (corelimit.go)
			if _, err := tx.grantSpecializedCores(count, time.Now()); err != nil {
				return err
			}
		// motor: passes' PT, META duplicates, event build tickets
		case kind == dropTypeVItem && isPassPt(id):
			// a pass's pt (the cruise's 59599, Black Friday's 65107): the
			// running pass's data1 (passes.go)
			if err := tx.addPassPt(id, count); err != nil {
				return err
			}
		// motor: passes' PT, META duplicates, event build tickets
		case kind == dropTypeVItem && id == vitemRemasterTicket:
			// the War Archives tickets, capped as the client caps them
			if err := tx.addRemasterTickets(count); err != nil {
				return err
			}
		case kind == dropTypeVItem && chapterTicketItems[id].kind != 0:
			// Handover Permits, kept by expiry as the client adds them
			if err := tx.addChapterTickets(id, count, time.Now()); err != nil {
				return err
			}
		case kind == dropTypeVItem && (id == vitemWorldBossPt || id == vitemWorldBossPastPt):
			// the META Showdown coordinates, kept with their daily caps
			if err := tx.addWorldBossSummonPt(id, count); err != nil {
				return err
			}
		case kind == dropTypeVItem && cityRebuild.ptItems[id] != 0:
			// a City Rebuild activity's koban, kept by its city
			if err := tx.addCityRebuildPt(cityRebuild.ptItems[id], count); err != nil {
				return err
			}
		case kind == dropTypeVItem && auction.coins[id]:
			// Bid Coins (virtual_type 31), kept with the auction's state
			if err := tx.addAuctionGold(count); err != nil {
				return err
			}
		case kind == dropTypeVItem && islandDraw.tickets[id] != 0:
			// the island outfit draw's tickets, its activity's data1
			if err := tx.addDrawTickets(islandDraw.tickets[id], count); err != nil {
				return err
			}
		// motor: passes' PT, META duplicates, event build tickets
		case kind == dropTypeVItem && buildTickets[id] != 0:
			// the event build tickets (virtual_type 22), their ticket
			// activity's data1 as well
			// motor: as the client adds it [client: model/vo/drop.lua, virtual_type 22]
			if err := tx.addDrawTickets(buildTickets[id], count); err != nil {
				return err
			}
		case kind == dropTypeMetaPt:
			if err := tx.addMetaPt(id, count); err != nil {
				return err
			}
		// motor: a building material, virtual_type 12, to the open building page (buildingbuff.go)
		case kind == dropTypeVItem && isBuildingMaterial(id):
			if err := tx.addBuildingMaterial(id, count, time.Now()); err != nil {
				return err
			}
		// motor: the mall's gold and Manjuu, virtual_type 103, to the mall (mall.go)
		case kind == dropTypeVItem && mallItems()[id] != 0:
			shown, err := tx.addMallItem(id, count, time.Now())
			if err != nil {
				return err
			}
			entry.Number = proto.Uint32(shown) // motor: a Manjuu's count is its own id, as the client reads it
		// motor: the inn's coins and Sycee, virtual_type 103, to the inn (town2.go)
		case kind == dropTypeVItem && townCoinItems()[id] != 0:
			if err := tx.addTownCoins(id, count, time.Now()); err != nil {
				return err
			}
		// motor: ballots, virtual_type 2, to the open vote pages' data1 (voting.go)
		case kind == dropTypeVItem && ballotItems()[id]:
			if err := tx.addBallots(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a Reverse Pac-Man page's items, virtual_type 103, to its bag (reversepacman.go)
		case kind == dropTypeVItem && pacmanItems()[id] != 0:
			if err := tx.addPacmanItem(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a hot spring's coins, virtual_type 24, to its open pool's data2 (hotspring.go)
		case kind == dropTypeVItem && hotSpringCoins()[id] != 0:
			if err := tx.addHotSpringCoins(id, count, time.Now()); err != nil {
				return err
			}
		// motor: red envelopes, virtual_type 11, to their open activity's data1 (redpackets.go)
		case kind == dropTypeVItem && redPacketItems()[id] != 0:
			if err := tx.addRedPackets(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a firework, virtual_type 25, made in its open activity (fireworks.go)
		case kind == dropTypeVItem && fireworkItems()[id] != 0:
			if err := tx.addFirework(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a board's Exploration or Landmark Points, to its data2 or data3 (worldinpicture.go)
		case kind == dropTypeVItem && worldPictureItems()[id].activity != 0:
			if err := tx.addWorldPicturePoints(id, count, time.Now()); err != nil {
				return err
			}
		// motor: Exploration Points of the Manjuu Chronicles, to its data3 (expedition.go)
		case kind == dropTypeVItem && expeditionItems()[id] != 0:
			if err := tx.addExplorationPoints(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a dojo's Teachings, virtual_type 99, to its data1 (train.go)
		case kind == dropTypeVItem && trainPoints()[id] != 0:
			if err := tx.addTrainPoints(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a castle's die, virtual_type 99, to its data2 (castle.go)
		case kind == dropTypeVItem && castleDice()[id] != 0:
			if err := tx.addCastleDice(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a delegation's exp item, virtual_type 30, to the medal of the character chosen (loveletterup.go)
		case kind == dropTypeVItem && loveLetterExpItems()[id] != 0:
			if err := tx.addLoveLetterExp(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a holiday villa's item, its link_id the villa, to its bag (holidayvilla.go)
		case kind == dropTypeVItem && villaItems()[id] != 0:
			if err := tx.addVillaItem(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a frontier town's Prosperity and Ingots, virtual_type 27 and 28 (frontiertown.go)
		case kind == dropTypeVItem && frontierItems()[id] != 0:
			shown, err := tx.addFrontierItem(id, count, time.Now())
			if err != nil {
				return err
			}
			entry.Number = proto.Uint32(shown) // motor: Ingots in the town's units, as the client reads the award
		// motor: a lottery wheel's voucher, virtual_type 16, to its data1 (shakebeads.go)
		case kind == dropTypeVItem && beadTickets()[id]:
			if err := tx.addBeadTickets(id, count, time.Now()); err != nil {
				return err
			}
		// motor: a board's extra rolls, virtual_type 9 (monopoly.go)
		case kind == dropTypeVItem && boardDice()[id] != 0:
			if err := tx.addBoardRolls(id, count, time.Now()); err != nil {
				return err
			}
		// motor: the lent ship given for good, virtual_type 17 (npcloans.go)
		case kind == dropTypeVItem && npcGiftItems()[id] != 0:
			if err := tx.grantNpcGift(npcGiftItems()[id]); err != nil {
				return err
			}
		// motor: an instant commander level, virtual_type 23 (experience.go)
		case kind == dropTypeVItem && packageLevels()[id] != 0:
			if err := tx.raiseToLevel(packageLevels()[id]); err != nil {
				return err
			}
		// motor: an item of the event's bag, its link_id (eventmissionkinds.go)
		case kind == dropTypeVItem && bagItems()[id] != 0:
			if err := tx.addActivityItem(bagItems()[id], id, count); err != nil {
				return err
			}
		case kind == dropTypeVItem:
			first := false                // motor: a puzzle's piece not held (eventmissionkinds.go)
			if puzzleOfPiece()[id] != 0 { // motor: idem
				held, err := puzzlePieceHeld(tx.ctx, tx.Queries, tx.commanderID, id) // motor: idem
				if err != nil {                                                      // motor: idem
					return err // motor: idem
				} // motor: idem
				first = !held // motor: idem
			} // motor: idem
			if err := tx.AddVirtualItem(id, count); err != nil {
				return err
			}
			if first { // motor: idem
				tx.puzzlePieceGot(id, time.Now()) // motor: idem
			} // motor: idem
			if err := tx.countSticker(id); err != nil { // motor: the event album's medal (trophycounts.go)
				return err // motor: idem
			} // motor: idem
			showStickerAsMedal(entry) // motor: a sticker shows as its medal, for the album (activitymedals.go)
		case kind == dropTypeIconFrame || kind == dropTypeChatFrame || kind == dropTypeCover || kind == dropTypeCombatUI:
			if err := tx.addAttireFrame(kind, id); err != nil {
				return err
			}
		case kind == dropTypeRyza:
			// the Atelier's materials
			if err := tx.addAtelierItem(id, count); err != nil {
				return err
			}
		case kind == dropTypeSpWeapon:
			if err := tx.addSpWeapons(id, count); err != nil {
				return err
			}
		case kind > dropTypeUseActivityDrop && kind != dropTypeRyza && activityDropTypes[kind].ActivityID != 0:
			// an activity's own items, kept in its virtual bag
			if err := tx.addActivityItem(activityDropTypes[kind].ActivityID, id, count); err != nil {
				return err
			}
		case kind == dropTypeDorm3dFurniture || kind == dropTypeDorm3dGift || kind == dropTypeDorm3dSkin:
			// the Private Quarters' furniture, gifts and outfits
			if err := tx.addDorm3dDrop(kind, id, count); err != nil {
				return err
			}
		case kind == dropTypeMeowfficer:
			added, err := tx.grantMeowfficers(entry)
			if err != nil {
				return err
			}
			cats = append(cats, added...)
		// motor: a buff, kept on its activity as the client adds it (activitybuffs.go)
		case kind == dropTypeBuff:
			if err := tx.addActivityBuff(id, time.Now()); err != nil {
				return err
			}
		case kind == dropTypeEmoji: // motor: a chat sticker earned (emojis.go)
			if err := tx.addAttireFrame(kind, id); err != nil {
				return err
			}
		case kind == dropTypeCG: // motor: a CG illustration (cgillustrations.go)
			if err := tx.addCgIllustration(id); err != nil { // motor: idem
				return err // motor: idem
			} // motor: idem
		case kind == dropTypeGallery: // motor: a gallery picture won as a prize (gallerydrops.go)
			if err := tx.unlockGalleryDrop(id); err != nil { // motor: idem
				return err // motor: idem
			} // motor: idem
		default:
			logger.WithFields("Drops", logger.FieldValue("type", kind), logger.FieldValue("id", id)).Warn("drop not stored")
		}
	}
	// motor: the collection pages count what the answer says, as the client does (eventpages.go)
	for _, entry := range drops { // motor: idem
		if err := tx.countCollected(entry.GetType(), entry.GetId(), entry.GetNumber(), time.Now()); err != nil { // motor: idem
			return err // motor: idem
		} // motor: idem
	} // motor: idem
	if len(island) > 0 {
		if err := tx.addIslandDrops(island); err != nil {
			return err
		}
	}
	if len(cats) > 0 {
		// CommanderProxy adds them ahead of the reply, whose award window
		// shows the newest as many as the drops it lists
		// (ContextMediator ON_ACHIEVE, GetNewestCommander)
		tx.push(&protobuf.SC_25039{CommanderList: cats})
	}
	return nil
}

// weightedPick draws the index of one of items by weight, roll(n) being a
// random number below n; -1 when no item weighs anything.
func weightedPick[T any](roll func(n uint32) uint32, items []T, weight func(T) uint32) int {
	total := uint32(0)
	for _, item := range items {
		total += weight(item)
	}
	if total == 0 {
		return -1
	}
	n := roll(total)
	for i, item := range items {
		if n < weight(item) {
			return i
		}
		n -= weight(item)
	}
	return -1
}

// dropInfo is one DROPINFO of a reward: a DROP_TYPE_*, an id and a count.
func dropInfo(kind, id, number uint32) *protobuf.DROPINFO {
	return &protobuf.DROPINFO{Type: proto.Uint32(kind), Id: proto.Uint32(id), Number: proto.Uint32(number)}
}

// configDrops turns a config table's [[type, id, count], ...] into the
// DROPINFOs of a reward about to be given.
// motor: its mystery items are drawn here, so it is not for showing a list.
func configDrops(drops [][]uint32) []*protobuf.DROPINFO {
	var list []*protobuf.DROPINFO
	for _, entry := range drops {
		if len(entry) >= 3 {
			// motor: a resource's placeholder item is its resource (eventpt.go)
			kind, id := placeholderDrop(entry[0], entry[1])
			// motor: the mall's Random Manjuu, each one drawn (mall.go)
			if kind == dropTypeVItem && id == vitemRandomManjuu {
				list = append(list, randomManjuu(entry[2])...)
				continue
			}
			// motor: a mystery item, real or virtual, is what it stands for (mysterydrops.go)
			if (kind == dropTypeItem || kind == dropTypeVItem) && mysteryPlaceholder(id) {
				list = append(list, resolveContent(nil, dropTypeItem, id, entry[2])...)
				continue
			}
			list = append(list, dropInfo(kind, id, entry[2]))
		}
	}
	return list
}
