-- A meowfficer can be in a regular fleet and in an extreme challenge fleet
-- (102, 103) at once: the client checks the two sets of fleets apart
-- (FleetProxy:getCommanders and the challenge's own screen). The table loses
-- its one-row-per-meowfficer rule; the server keeps a meowfficer once per
-- set when it assigns one (CS_25006).
CREATE TABLE fleet_meowfficers_sets (
	commander_id  INTEGER NOT NULL REFERENCES commanders (id),
	fleet_id      INTEGER NOT NULL,
	pos           INTEGER NOT NULL,
	meowfficer_id INTEGER NOT NULL REFERENCES meowfficers (id),
	PRIMARY KEY (commander_id, fleet_id, pos)
);
INSERT INTO fleet_meowfficers_sets (commander_id, fleet_id, pos, meowfficer_id)
	SELECT commander_id, fleet_id, pos, meowfficer_id FROM fleet_meowfficers;
DROP TABLE fleet_meowfficers;
ALTER TABLE fleet_meowfficers_sets RENAME TO fleet_meowfficers;
CREATE INDEX fleet_meowfficers_meowfficer_id ON fleet_meowfficers (meowfficer_id);
