//go:build !core

package game

// The ships a rotation's rate-up notices add to a permanent pool.
//
// Now and then the official server moves ships of past events to the
// permanent pools and says so in a notice of the pool: "Noshiro, Kazagumo,
// Shirayuki and Kasumi added to standard build pool!". The client's archive
// tells today's ways to get each ship, and some of those have left the pools
// since, for the Medal Exchange or the Requisition Center, so a rotation
// announced ships that never came. While its notice is open the pool has
// them, as it did then.
//
// "and others" names nobody. A rotation merges the notices of a pool in one,
// their texts apart with " / " (gamedata/local_rateups.go).

import (
	"regexp"
	"strings"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// poolAddition is a notice's sentence with the ships it names.
var poolAddition = regexp.MustCompile(`(?i)^\s*(.+?)\s+added to (?:the )?standard build pool`)

// noticeShips are the ships the text of a notice names as added to its pool,
// with a rotation active.
func noticeShips(notice string) []string {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return nil
	}
	return shipsAdded(notice)
}

func shipsAdded(notice string) []string {
	var ships []string
	for text := range strings.SplitSeq(notice, " / ") {
		match := poolAddition.FindStringSubmatch(text)
		if match == nil {
			continue
		}
		for name := range strings.SplitSeq(strings.ReplaceAll(match[1], " and ", ","), ",") {
			if name = strings.TrimSpace(name); name != "" && name != "others" && name != "more" {
				ships = append(ships, name)
			}
		}
	}
	return ships
}

// The layer comes in through the engine's extension points.
func init() {
	noticeShipsExt = noticeShips
}
