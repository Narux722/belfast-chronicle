package game

// The tasks of the hidden activity 980001 (type 13, always open): 8001 to
// 8003, "Finish the character's growth process 1 time", give the vouchers
// (drop type 41: 12, 11 and 13) that start the island's TB, Navi and Lora
// chains. 8001 has sub_type 1070 with any target: the first nurture game
// (TB) ended. 8002 and 8003 have sub_type 1071 with target 1 and 2: the
// child2_data character's game ended. A game ended is one with an ending
// picked: TB's completed endings (CS_27008), a character's finished ones
// (CS_29005). Worked out from that state at login and on a claim, and
// counted when the ending is picked so the client sees it then.

const (
	taskSubEducateEnded    = 1070 // TB's growth finished
	taskSubNewEducateEnded = 1071 // a child2_data character's growth finished (target: the character)
)

// educateEndProgress is the progress of a task of sub type 1070 or 1071, ok
// false for other sub types.
func (s *questState) educateEndProgress(config taskConfig, target uint32) (uint32, bool, error) {
	switch config.SubType {
	case taskSubEducateEnded:
		state, err := loadEducate(s.ctx, s.queries, s.commanderID)
		if err != nil || state == nil || len(state.Completed) == 0 {
			return 0, true, err
		}
		return 1, true, nil
	case taskSubNewEducateEnded:
		ne, err := loadNeGame(s.ctx, s.queries, s.commanderID, target)
		if err != nil || ne == nil || len(ne.perm.Finished) == 0 {
			return 0, true, err
		}
		return 1, true, nil
	}
	return 0, false, nil
}
