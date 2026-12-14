package game

// The exploration achievements' rules the engine lacked:
//   - "Retrieve sources from enhanced fleets N" (10 achievements): the wiki
//     EN (List of OpSi Zones, Objectives): picking up the Siren Alarm
//     counts; the Promoted "Pawn"'s outcome 6100 brings the Siren Alarm
//     6103, whose first effect raises it;
//   - "Repel Promoted 'Pawn' fleet ambushes N" (11): an ambush repelled,
//     counted when the Ambush Node's (6102) or the Scavenger Mk. I's
//     (5601) last effect runs, the reward after its battle is won (the
//     CN wiki: 强化型「棋子」伏击);
//   - the hidden resource nodes count as resource nodes (CN wiki 资源点);
//   - only the Explorable and Safe Zones count (the wiki EN: "Only
//     Explorable and Secured/Safe Zones will count").
// With them, all 72 zones can reach their fifth star. The sources are the
// wikis' (weak).

const (
	worldSourcesTarget = 5405 // Retrieve sources from enhanced fleets N
	worldAmbushTarget  = 4305 // Repel Promoted "Pawn" fleet ambushes N
	worldReconTarget   = 1102 // Perform Reconnaissance N time(s) in anomalous zones
)

// worldCountedEffect is the effect whose run counts an event for its
// achievement: the first, or for an ambush the last (its reward). An anomaly
// node counts when a fleet stands on it, not for what it does by itself on
// entering the zone: the hold it ends in (worldrecon.go), or nothing for the
// events that only place it.
func worldCountedEffect(id uint32, effects []uint32) uint32 {
	if anchor, ok := worldEventTriggers[id]; ok && anchor < len(worldTriggerAnchors) {
		for _, target := range worldTriggerAnchors[anchor].targets {
			if target == worldAmbushTarget {
				return effects[len(effects)-1]
			}
			if target == worldReconTarget && worldEffects[effects[0]].AutoActivate > 0 {
				if last := effects[len(effects)-1]; worldHold(last) {
					return last
				}
				return 0
			}
		}
	}
	return effects[0]
}

// worldAchievementZone tells whether what happens on a map counts for the
// exploration achievements: an Explorable or Safe Zone.
func worldAchievementZone(randomID uint32) bool {
	zone := worldZones[randomID]
	return zone == worldZoneExplorable || zone == worldZoneSafe
}
