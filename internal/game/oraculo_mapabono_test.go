package game

// Pruebas del bono de limpieza de los capítulos 9 a 16.

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
)

// bonoDeLaWiki lee la columna "Coins (clear)" (o "Avg Coins (clear)") de la
// tabla "Oil Caps and Farming Efficiency" de la página de la wiki EN del
// capítulo: [min, max] por etapa.
func bonoDeLaWiki(t *testing.T, capitulo int) map[uint32][2]uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", "wiki", "en", "texto", "Chapter "+strconv.Itoa(capitulo)+".md"))
	if err != nil {
		t.Skipf("sin la wiki EN bajada: %v", err)
	}
	texto := string(raw)
	texto = texto[strings.Index(texto, "Oil Caps and Farming Efficiency"):]
	numeros := regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)
	bonos := map[uint32][2]uint32{}
	lineas := strings.Split(texto, "\n")
	for i, linea := range lineas {
		celda := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(linea), "|"))
		m := regexp.MustCompile(`^` + strconv.Itoa(capitulo) + `-([1-4])$`).FindStringSubmatch(celda)
		if m == nil {
			continue
		}
		var celdas []string // las celdas que siguen (líneas que empiezan con "|")
		for _, siguiente := range lineas[i+1:] {
			if l := strings.TrimSpace(siguiente); strings.HasPrefix(l, "|") {
				celdas = append(celdas, strings.TrimSpace(strings.TrimPrefix(l, "|")))
			}
			if len(celdas) == 6 {
				break
			}
		}
		if len(celdas) < 6 {
			continue
		}
		valor := celdas[5] // Map | escolta | jefe | sub | por salida | mapa | limpieza
		if j := strings.Index(valor, ","); j >= 0 { // 15-4: "~2852-3097, 2970": el rango
			valor = valor[:j]
		}
		var vals []uint32
		for _, n := range numeros.FindAllString(valor, -1) {
			f, _ := strconv.ParseFloat(n, 64)
			vals = append(vals, uint32(math.Round(f)))
		}
		etapa, _ := strconv.Atoi(m[1])
		id := uint32(capitulo*100 + etapa)
		switch len(vals) {
		case 1:
			bonos[id] = [2]uint32{vals[0], vals[0]}
		case 2:
			bonos[id] = [2]uint32{vals[0], vals[1]}
		}
	}
	return bonos
}

// TestOraculo_Limpieza_BonoDeLaWiki: el bono de cada etapa de los
// capítulos 9 a 16 es el de la wiki EN (wiki débil).
func TestOraculo_Limpieza_BonoDeLaWiki(t *testing.T) {
	for capitulo := 9; capitulo <= 16; capitulo++ {
		wiki := bonoDeLaWiki(t, capitulo)
		if len(wiki) != 4 {
			t.Errorf("capítulo %d: la wiki da %d etapas (%v)", capitulo, len(wiki), wiki)
		}
		for id, rango := range wiki {
			if got := clearBonusCoins[id]; got != rango {
				t.Errorf("%d: bono %v, la wiki %v", id, got, rango)
			}
		}
	}
}

// TestMotor_Limpieza_Bono: vencer al jefe de 9-1 en limpieza suma oro
// dentro de 650–750; fuera de limpieza, con otra flota o antes del 9, nada.
func TestMotor_Limpieza_Bono(t *testing.T) {
	jefe := expeditionTemplate{Type: expeditionTypeBoss}
	comun := expeditionTemplate{Type: 1}
	limpieza := func(id uint32, loop bool) *chapterSession {
		s := &chapterSession{template: chapterTemplateFor(id, loop)}
		s.info = newChapter(s.template, sortieFleets{}, 0)
		if loop {
			s.info.LoopFlag = proto.Uint32(1)
		}
		return s
	}
	s := limpieza(901, true)
	vistos := map[uint32]bool{}
	for range 2000 {
		d := clearBonus(s, jefe)
		if len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != ResourceGold || d[0].GetNumber() < 650 || d[0].GetNumber() > 750 {
			t.Fatalf("9-1 en limpieza: %v (oro 650–750)", d)
		}
		vistos[d[0].GetNumber()] = true
	}
	if !vistos[650] || !vistos[750] {
		t.Errorf("el sorteo no llega a los bordes de 650–750")
	}
	for _, caso := range []struct {
		s    *chapterSession
		exp  expeditionTemplate
		name string
	}{{limpieza(901, false), jefe, "9-1 normal"}, {s, comun, "9-1 flota común"}, {limpieza(804, true), jefe, "8-4 en limpieza"}} {
		if d := clearBonus(caso.s, caso.exp); len(d) != 0 {
			t.Errorf("%s: bono %v", caso.name, d)
		}
	}
}
