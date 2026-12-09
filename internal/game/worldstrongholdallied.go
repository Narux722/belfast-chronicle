package game

// A Siren Stronghold's allied nodes and its retake (motor).
//
//   - The two allied nodes stand from the start, on the layout's cells X020
//     and X021, and the fleets come in split between them, two and two
//     (wiki JP 大型作戦/作戦: "スタート時は二箇所の味方陣地に2艦隊ずつ別れて
//     配置される"; the guide of the EN community: "You spawn with 2
//     'controlled' nodes and 5 'siren' nodes"; wiki CN: 2 allied nodes in
//     every Stronghold). Before, the engine had none and turned a captured
//     Siren node into one when a retake came.
//   - There is a single retake: the root event arms 6000002 and 6000003, and
//     each of the four retaking fleets (Obstructor 6020410/6021410, Navigator
//     6020411/6021411) closes both as it shows. It comes at the second or the
//     third node captured (wiki JP: "2〜3つ陣地を占領すると"; the guide: "after
//     you clear 3 siren zones"), against one of the allied nodes: its marker
//     6020400 becomes one of the two fleets (the tables' unreferenced
//     60003010 / 60003011). Which of the two captures and which fleet is
//     drawn evenly [inferred].
//   - Unless beaten, it retakes the node after 1 to 5 turns (the guide: "will
//     capture the zone ... after 1-5 turns if not defeated"), drawn evenly
//     [inferred]; before, three moves (a guess).

const strongholdAlliedCells = 20 // X020, X021 of a layout family

// placeStrongholdAllied builds a layout family's two allied nodes and picks
// the capture that brings the retake.
func (op *worldOp) placeStrongholdAllied(template *worldTemplate, family uint32) {
	sh := op.m.Stronghold
	for i, allied := range strongholdAllied {
		cell, ok := eventCell(family*1000 + strongholdAlliedCells + uint32(i))
		if !ok || !structureFits(template, cell, allied) {
			continue
		}
		op.buildStructure(allied, cell)
		sh.Allied = append(sh.Allied, worldStrongholdNode{Root: cell, Structure: allied})
	}
	if len(sh.Allied) > 0 {
		sh.RetakeAt = 2 + uint32(op.rng.IntN(2))
	}
}

// alliedRetakeDue begins the retake once its capture comes: true when the
// Stronghold has allied nodes of its own (the retake is theirs then).
func (op *worldOp) alliedRetakeDue(captured uint32) bool {
	sh := op.m.Stronghold
	if len(sh.Allied) == 0 {
		return false
	}
	if sh.Retake == nil && sh.Retakes == 0 && captured >= sh.RetakeAt {
		pick := op.rng.IntN(len(sh.Allied))
		node := sh.Allied[pick]
		fleet := node.Structure + structureFlagship + uint32(op.rng.IntN(2)) // Obstructor or Navigator
		op.replaceEvents(node.Structure+structureFlagship-10, fleet)
		sh.Retakes = 1
		sh.Retake = &worldRetake{Node: pick, Allied: true, Turns: 1 + uint32(op.rng.IntN(5))}
	}
	return true
}

// alliedRetakeRound counts the enemy's round against an allied node's
// retake: out of turns, the node is retaken (6020420 / 6021420, whose
// effects the client runs; the Navigator, which they don't name, goes
// with it).
func (op *worldOp) alliedRetakeRound() {
	sh := op.m.Stronghold
	if sh == nil || sh.Retake == nil || !sh.Retake.Allied {
		return
	}
	node := sh.Allied[sh.Retake.Node]
	if !op.m.eventOn(flagships(node.Structure)...) {
		sh.Retake = nil // beaten
		return
	}
	if sh.Retake.Turns > 1 {
		sh.Retake.Turns--
		return
	}
	sh.Retake = nil
	for _, a := range op.m.Attachments {
		if a.Type == worldAttachEvent && a.ID == node.Structure+structureFlagship+1 {
			op.m.removeAttachment(a)
			op.mark([2]uint32{a.Row, a.Column})
			break
		}
	}
	retake := newWorldEvent(node.Structure+structureRetake, node.Root[0], node.Root[1])
	if op.m.addAttachment(retake) {
		op.mark(node.Root)
	}
}

// strongholdStartCells are the cells the fleets come in on in a Stronghold
// with allied nodes: by turns, the free ones nearest each node.
func strongholdStartCells(m *worldMap, n int) [][2]uint32 {
	sh := m.Stronghold
	if sh == nil || len(sh.Allied) == 0 || n == 0 {
		return nil
	}
	near := make([][][2]uint32, len(sh.Allied))
	for i, node := range sh.Allied {
		near[i] = m.nearestFree(node.Root, n)
	}
	var cells [][2]uint32
	taken := map[[2]uint32]bool{}
	for k := 0; len(cells) < n && k < n; k++ {
		for i := range near {
			if len(cells) == n {
				break
			}
			for _, cell := range near[i] {
				if !taken[cell] {
					taken[cell] = true
					cells = append(cells, cell)
					break
				}
			}
		}
	}
	return cells
}
