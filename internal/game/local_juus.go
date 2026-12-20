//go:build !core

package game

// Juustagram for one player. The official server pushes a post to whoever
// plays while it is new, so a commander made later never sees the old ones,
// and nothing ties the feed to the events being replayed. With the layer:
//
//   - the posts the client keeps (juusarchive.go) are the commander's, up to
//     the end of the running rotation's period: the feed of a rotation ends
//     where its events do. The ones from before the period come read, the
//     period's own are new;
//   - a post or a group chat from after the period waits for its rotation:
//     the game reads its date moved to the far future and doesn't ask for
//     it, and what was unlocked before is left out meanwhile (nothing is
//     lost: it is back with a later rotation);
//   - the texts the EN client never had translated (the 2020 New Year posts)
//     or has in the wrong place are the ones of juus_texts.json, in the
//     server's copy of the table and in the game's, and the ones its tables
//     escape twice (the game writes \"riggings\" with the bars) are unescaped;
//   - the pictures go through the local CDN, which keeps them.
//
// With the official calendar there is no period: every kept post is given,
// read.
//
// data/<region>/server/juus.json:
//
//	{"enabled": true, "archive": true, "follow_rotation": true, "texts": true, "local_pictures": true}

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

type juusSettings struct {
	Enabled        bool `json:"enabled"`
	Archive        bool `json:"archive"`
	FollowRotation bool `json:"follow_rotation"`
	Texts          bool `json:"texts"`
	LocalPictures  bool `json:"local_pictures"`
}

// juusLayer is what the layer does with Juustagram, zero when off.
var juusLayer struct {
	juusSettings
	start, end time.Time         // the running rotation's period, zero without one
	texts      map[string]string // juus_texts.json
	pictures   string            // the local CDN's picture address, "" without it
}

// juusFarFuture is the date of what waits for a later rotation or for a
// server that has it, as the client's tables write dates.
var juusFarFuture = [][]int{{2037, 12, 31}, {0, 0, 0}}

// loadJuusLayer reads juus.json and what it needs. Called when the engine
// loads the texts, before anything uses the rest.
func loadJuusLayer() {
	juusLayer.juusSettings, juusLayer.start, juusLayer.end = juusSettings{}, time.Time{}, time.Time{}
	juusLayer.texts, juusLayer.pictures = nil, ""
	raw, err := gamedata.ServerFile("juus.json")
	if err != nil || raw == nil {
		return
	}
	var settings juusSettings
	if err := gamedata.DecodeStrict(raw, &settings); err != nil {
		logger.WithFields("Juus").Warn(fmt.Sprintf("juus.json: %v (Juustagram as the official server)", err))
		return
	}
	if !settings.Enabled {
		logger.WithFields("Juus").Info("off: Juustagram as the official server")
		return
	}
	juusLayer.juusSettings = settings
	if settings.FollowRotation {
		juusLayer.start, juusLayer.end = juusRotationPeriod()
	}
	if settings.Texts {
		juusLayer.texts = juusTranslations()
	}
	if settings.LocalPictures {
		juusLayer.pictures = juusPictureBase()
	}
	until := "every post"
	if !juusLayer.end.IsZero() {
		until = "posts until " + juusLayer.end.Format(time.DateOnly)
	}
	logger.WithFields("Juus").Info(fmt.Sprintf("on: archive %v (%s), %d texts, pictures through the local CDN %v", settings.Archive, until, len(juusLayer.texts), juusLayer.pictures != ""))
}

// juusRotationPeriod is the running rotation's period, zero with the
// official calendar. The last rotation has no end: what comes after it is
// newer than its data.
func juusRotationPeriod() (start, end time.Time) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return start, end
	}
	latest := true
	for _, rotation := range config.Rotations {
		if rotation.ID == config.Active {
			start, end, ok = gamedata.RotationPeriod(config, rotation)
		}
	}
	if !ok || start.IsZero() {
		return time.Time{}, time.Time{}
	}
	for _, rotation := range config.Rotations {
		if other, _, ok := gamedata.RotationPeriod(config, rotation); ok && other.After(start) {
			latest = false
		}
	}
	if latest {
		return start, time.Time{}
	}
	return start, end
}

// juusTranslations are juus_texts.json's texts, by key.
func juusTranslations() map[string]string {
	raw, err := gamedata.ServerFile("juus_texts.json")
	if err != nil || raw == nil {
		return nil
	}
	var file struct {
		Texts map[string]string `json:"texts"`
	}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("Juus").Warn(fmt.Sprintf("juus_texts.json: %v (the client's texts stay)", err))
		return nil
	}
	return file.Texts
}

// juusPictureBase is where the game finds the local CDN's pictures, "" when
// the local CDN is off.
func juusPictureBase() string {
	raw, err := os.ReadFile(gamedata.LocalCDNConfigPath())
	if err != nil {
		return ""
	}
	var cdn struct {
		Enabled   bool   `json:"enabled"`
		PublicURL string `json:"public_url"`
	}
	if json.Unmarshal(raw, &cdn) != nil || !cdn.Enabled || cdn.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(cdn.PublicURL, "/") + "/pic/"
}

// juusAfterPeriod is whether a date is past the running rotation's period.
func juusAfterPeriod(raw json.RawMessage) bool {
	at, ok := gamedata.ConfigTime(raw)
	return ok && !juusLayer.end.IsZero() && !at.Before(juusLayer.end)
}

// localJuusPost is juusPostExt with the layer.
func localJuusPost(id uint32, has bool) (shown, read bool) {
	config, ok := juusPostConfigs[id]
	if !ok || !juusLayer.Enabled {
		return has, false
	}
	at, dated := config.posted()
	if dated && !juusLayer.end.IsZero() && !at.Before(juusLayer.end) {
		return false, false
	}
	if has || config.Active != 0 || !juusLayer.Archive {
		return has, false
	}
	return true, juusLayer.start.IsZero() || (dated && at.Before(juusLayer.start))
}

// juusChatDates are the dated chat topics' dates (activity_ins_chat_group
// trigger_type 3), by topic.
func juusChatDates() map[uint32]json.RawMessage {
	rows, err := gamedata.Table[struct {
		Type  uint32            `json:"trigger_type"`
		Param []json.RawMessage `json:"trigger_param"`
	}]("activity_ins_chat_group")
	if err != nil {
		return nil
	}
	dates := map[uint32]json.RawMessage{}
	for id, row := range rows {
		if row.Type == 3 && len(row.Param) > 0 {
			dates[id] = row.Param[0]
		}
	}
	return dates
}

// juusChatDatesOnce keeps juusChatDates for the requests.
var juusChatDatesOnce = sync.OnceValue(juusChatDates)

// clientJuus sets the game's rows the layer changes (ClientDerived).
func clientJuus(set func(table, key, field string, value any)) {
	if !juusLayer.Enabled {
		return
	}
	id := func(n uint32) string { return strconv.FormatUint(uint64(n), 10) }
	for _, key := range slices.Sorted(maps.Keys(juusLayer.texts)) {
		set("activity_ins_language", key, "value", juusLayer.texts[key])
	}
	for _, post := range slices.Sorted(maps.Keys(juusPostConfigs)) {
		config := juusPostConfigs[post]
		// a post the server has no text of waits too: the game asks for it as
		// soon as its time comes, and tells the player about the refusal
		if config.Active != 0 && (juusPosts[post] == nil || juusAfterPeriod(config.Time)) {
			set("activity_ins_template", id(post), "time", juusFarFuture)
		}
		if config.Active == 0 && juusLayer.pictures != "" {
			if config.Picture != "" {
				set("activity_ins_template", id(post), "picture_persist", localJuusPicture(config.Picture, false))
			}
			if config.OAPic != "" {
				set("activity_ins_template", id(post), "oalist_pic_persist", localJuusPicture(config.OAPic, true))
			}
		}
	}
	dates := juusChatDates()
	for _, topic := range slices.Sorted(maps.Keys(dates)) {
		if juusAfterPeriod(dates[topic]) {
			set("activity_ins_chat_group", id(topic), "trigger_param", []any{juusFarFuture})
		}
	}
}

// localJuusPicture is juusPictureExt with the layer: the same file name in
// the local CDN. A post with the one picture for both places (nobody has its
// small one) takes the small one the client pack has beside it.
func localJuusPicture(url string, small bool) string {
	name := url[strings.LastIndex(url, "/")+1:]
	if juusLayer.pictures == "" || name == "" || !strings.HasPrefix(url, "https://") {
		return url
	}
	if small && !strings.Contains(url, "/pic/") {
		name = "small-" + name
	}
	return juusLayer.pictures + name
}

// juusUnescape undoes the second escaping some of the client's texts have.
var juusUnescape = strings.NewReplacer(`\"`, `"`, `\'`, `'`, `\n`, "\n", `\\`, `\`)

// The layer comes in through the engine's extension points.
func init() {
	juusTextsExt = func(texts map[string]string) {
		loadJuusLayer()
		if !juusLayer.Texts {
			return
		}
		if juusLayer.texts == nil {
			juusLayer.texts = map[string]string{}
		}
		for key, text := range texts {
			if _, ok := juusLayer.texts[key]; ok {
				continue
			}
			if plain := juusUnescape.Replace(text); plain != text {
				juusLayer.texts[key] = plain
			}
		}
		maps.Copy(texts, juusLayer.texts)
	}
	juusPostExt = localJuusPost
	juusPictureExt = localJuusPicture
	juusTopicExt = func(topic uint32) bool {
		if !juusLayer.Enabled || juusLayer.end.IsZero() {
			return true
		}
		date, dated := juusChatDatesOnce()[topic]
		return !dated || !juusAfterPeriod(date)
	}
}
