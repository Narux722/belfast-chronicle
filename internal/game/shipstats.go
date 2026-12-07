package game

// shipTemplateOf: a ship's ship_data_statistics row (local, 2026-11-29). Several handlers
// took a ship's type or nationality from its group's first star
// (template/10*10+1), but retrofits have a group of their own with only the
// retrofitted star: Helena Retrofit is 102284 alone, with no 102281. Their
// type came out 0, with no team, so an event Hard map's elite fleet with one
// of them was refused (CS_13101, "Revisa el mapa hard de los eventos"), and
// so were exercises and requisitions. The client reads the ship's own
// template (Ship:getConfig, Ship:getShipType): so does this, the first star
// only when the template has no row.
func shipTemplateOf(templateID uint32) shipTemplate {
	// ownableShips holds every star and variant (retrofits too),
	// shipTemplates the first stars only
	if template, ok := ownableShips[templateID]; ok {
		return template
	}
	if template, ok := shipTemplates[templateID]; ok {
		return template
	}
	return shipTemplates[templateID/10*10+1]
}
