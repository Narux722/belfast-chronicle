package game

// How long a sortie takes for the Operational Handover's record. The official
// notes of August 2026 leave out the main fleet's shelling ("excludes time spent
// firing Main Fleet volleys"; JP, "主力艦隊の主砲攻撃時間は消費時間に含まれません"), and
// the EN wiki (Combat) finds the map and the combat in it, and not the loading.
//
// The game tells how long each battle was by its own clock (CS_40003
// total_time, the one the volleys nearly stop), which is what the records of the
// boss stages already are (FinishStageCommand: UpdateRecord with total_time). So
// what goes by between a battle's start (CS_40001) and its end over that clock,
// the volleys and the loading, is taken off the sortie's. A battle whose clock
// says more than what went by takes nothing off.

import "time"

const (
	// handoverStore is the synthetic activity with the sortie's sums
	// (monthcard.go uses 990000007, akashigifts.go 990000008)
	handoverStore = 990000009
	handoverList  = 1

	handoverSortie = 1 // when the sortie they are of started
	handoverBegan  = 2 // when the battle being fought did, 0 for none
	handoverLeft   = 3 // the seconds left out so far
)

// handoverSums are the sums of the sortie, empty when they are another's.
func (tx *Tx) handoverSums(session *chapterSession) (map[uint32]uint32, error) {
	sums, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, handoverStore, handoverList)
	if err != nil {
		return nil, err
	}
	if sums[handoverSortie] != session.info.GetStartTime() {
		return map[uint32]uint32{}, nil
	}
	return sums, nil
}

// saveHandoverSums keeps the sums of the sortie.
func (tx *Tx) saveHandoverSums(session *chapterSession, began, left uint32) error {
	for key, value := range map[uint32]uint32{handoverSortie: session.info.GetStartTime(), handoverBegan: began, handoverLeft: left} {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, handoverStore, handoverList, key, value); err != nil {
			return err
		}
	}
	return nil
}

// handoverBattleBegins notes when a battle of the sortie starts.
func (tx *Tx) handoverBattleBegins(session *chapterSession, now time.Time) error {
	sums, err := tx.handoverSums(session)
	if err != nil {
		return err
	}
	return tx.saveHandoverSums(session, uint32(now.Unix()), sums[handoverLeft])
}

// handoverBattleEnds adds what the battle took over the seconds of its own
// clock to what is left out.
func (tx *Tx) handoverBattleEnds(session *chapterSession, clock uint32, now time.Time) error {
	sums, err := tx.handoverSums(session)
	if err != nil || sums[handoverBegan] == 0 {
		return err
	}
	left := sums[handoverLeft]
	if took := max(now.Unix()-int64(sums[handoverBegan]), 0); clock > 0 && took > int64(clock) {
		left += uint32(took) - clock
	}
	return tx.saveHandoverSums(session, 0, left)
}

// handoverLeftOut is how many seconds of the sortie its record leaves out.
func (tx *Tx) handoverLeftOut(session *chapterSession) (int64, error) {
	sums, err := tx.handoverSums(session)
	return int64(sums[handoverLeft]), err
}
