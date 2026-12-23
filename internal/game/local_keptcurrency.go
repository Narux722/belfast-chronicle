//go:build !core

package game

// A currency kept as the virtual item that shows it, of an event whose missions a
// rule changed since. The missions of Turmoil in the Ninja Castle paid the UR
// vouchers of the event's first run (65682), which the shop its rotation opens
// doesn't take, and pay the ones it does now (table_overrides.json): what was
// earned before is given as those.
var keptCurrencies = map[uint32]uint32{65682: 221015}

func init() {
	keptCurrencyExt = func(item uint32) uint32 {
		if now := keptCurrencies[item]; now != 0 {
			return now
		}
		return item
	}
}
