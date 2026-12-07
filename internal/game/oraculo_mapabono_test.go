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

