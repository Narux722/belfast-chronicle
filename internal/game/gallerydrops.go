package game

import (
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
)

// dropTypeGallery is DROP_TYPE_GALLERY (const.lua, clients from 9.4.82 on): a
// gallery_config picture won as a prize (gain_by 2, GalleryConst.GainBy.Drop).
// The client adds it to the unlocked pictures
// (AppreciateProxy:addPicIDToUnlockList, model/vo/drop) and counts it owned
// while it is unlocked (GalleryConst.isUnlocked); the login sends it back in
// SC_11003.appreciation.gallerys like the pictures unlocked with materials.
const dropTypeGallery = 35

// unlockGalleryDrop keeps a won picture unlocked, at no cost; a picture
// already unlocked stays as it is. An id the tables don't have is logged and
// skipped, as an unknown drop is.
func (tx *Tx) unlockGalleryDrop(id uint32) error {
	if _, ok := galleryEntries[id]; !ok {
		logger.WithFields("Drops", logger.FieldValue("type", dropTypeGallery), logger.FieldValue("id", id)).Warn("gallery picture not in gallery_config")
		return nil
	}
	_, err := tx.AddAppreciation(tx.ctx, db.AddAppreciationParams{CommanderID: tx.commanderID, Kind: appreciationGalleryUnlocked, ItemID: id})
	return err
}
