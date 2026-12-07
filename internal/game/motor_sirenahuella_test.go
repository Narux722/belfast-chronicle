package game

import (
	"maps"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Sirena_EstructurasNoEncierran:
// en cada zona Explorable y Safe, con su contenido desplegado como lo pide el
// juego (los efectos automáticos del controlador, uno por pedido) y la
// reparación del final, ningún "Pawn", nodo, cofre ni premio oculto queda
// encerrado por islas o rocas (las flotas llegan desde su casilla de
// entrada; las corrientes se pisan y los peones y nodos se despejan) ni
// debajo del dibujo de una isla. Con la ubicación vieja (solo la casilla
// del punto) quedaban 49 peones, 42 promovidos y 1.110 premios ocultos
// encerrados y 1.756 objetos bajo islas en 7.500 mapas.
func TestMotor_Sirena_EstructurasNoEncierran(t *testing.T) {
	var zonas []uint32
	for _, rid := range slices.Sorted(maps.Keys(worldRandomMaps)) {
		if z := worldZones[rid]; z == worldZoneExplorable || z == worldZoneSafe {
			zonas = append(zonas, rid)
		}
	}
	if len(zonas) < 100 {
		t.Fatalf("solo %d zonas Explorable y Safe", len(zonas))
	}
	mapas := 0
	for _, rid := range zonas {
		for seed := uint64(1); seed <= 2; seed++ {
			tid := drawWorldTemplate(rid, 9999, seed)
			template := worldTemplates[tid]
			if template == nil {
				continue
			}
			m := generateWorldMap(rid, tid, seed)
			op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(seed)}
			for range 5000 {
				i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool {
					return a.Type == worldAttachEvent && len(a.Effects) > 0 && worldEffects[a.Effects[0]].AutoActivate > 0
				})
				if i < 0 {
					break
				}
				next := m.Attachments[i]
				if err := op.event([2]uint32{next.Row, next.Column}, 0); err != nil {
					next.Effects = nil
				}
			}
			op.unfoldRepair()
			mapas++
			pared := func(c [2]uint32) bool {
				if land, ok := m.land(c); ok && land.Type == worldTerrainFog && land.Distance == 0 {
					return true
				}
				return slices.ContainsFunc(m.cellAttachments(c[0], c[1]), func(a *worldAttachment) bool {
					return a.alive() && !a.allows(worldObstaclePass) && !a.allows(worldObstacleArrive)
				})
			}
			starts := worldStartCells(m, 1)
			if len(starts) == 0 {
				continue
			}
			llega := map[[2]uint32]bool{starts[0]: true}
			cola := [][2]uint32{starts[0]}
			for len(cola) > 0 {
				c := cola[0]
				cola = cola[1:]
				for _, step := range worldSteps {
					n, ok := worldNeighbour(c, step)
					if ok && !llega[n] && template.isWalkable(n[0], n[1]) && !pared(n) {
						llega[n] = true
						cola = append(cola, n)
					}
				}
			}
			islas := map[[2]uint32]bool{}
			for _, a := range m.Attachments {
				if a.Type == worldAttachArtifact {
					islas[[2]uint32{a.Row, a.Column}] = true
				}
			}
			for _, a := range m.Attachments {
				c := [2]uint32{a.Row, a.Column}
				if a.Type == worldAttachArtifact || !a.alive() || (a.Type == worldAttachEvent && !a.allows(worldObstacleArrive)) {
					continue
				}
				if !llega[c] {
					t.Errorf("zona %d (semilla %d): %d en (%d,%d) encerrado", rid, seed, a.ID, c[0], c[1])
				}
				if islas[c] {
					t.Errorf("zona %d (semilla %d): %d en (%d,%d) bajo una isla", rid, seed, a.ID, c[0], c[1])
				}
			}
		}
	}
	t.Logf("%d zonas, %d mapas", len(zonas), mapas)
}
