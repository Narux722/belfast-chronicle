package game

// Effect type 53 inserts a sequence of effects before the event's next ones,
// in order: the client counts it among the types that insert effects, with
// 27, 35 and 36 (WorldMapAttachment, its effect list check). The Siren
// Scanning Facility uses it: its story option 1445 is 53 [1446, 1447, 1448]
// (pay 2 tuning items, a hidden node shows up, 50 % back to the story), so
// the device can be used 1 to 7 times (wiki EN, Operation Siren § Siren
// devices). It used to be ignored: an option charged nothing, revealed
// nothing and the device went away.

// worldEffectSequence is effect type 53.
const worldEffectSequence = 53
