package game

// Los datos del motor contra las tablas del cliente: cada tabla
// que el motor tiene (ShareCfg y sharecfgdata, más el overlay de server,
// sin las reglas de la capa) es igual a la del cliente 9.3.397, fila por fila.
// Es la misma comparación que el auditor de datos del plan, en Go, para que
// corra con las demás pruebas.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// tablasDelMotorSinCapa lee las tablas del motor como están en data\: las de
// ShareCfg y, encima, las de sharecfgdata, con las filas del overlay.
func tablasDelMotorSinCapa(t *testing.T) map[string]map[string]any {
	t.Helper()
	base := filepath.Join(datosPrueba, region.Current())
	salida := map[string]map[string]any{}
	for _, carpeta := range []string{"ShareCfg", "sharecfgdata"} {
		archivos, err := filepath.Glob(filepath.Join(base, carpeta, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, archivo := range archivos {
			nombre := strings.TrimSuffix(filepath.Base(archivo), ".json")
			var filas any
			if err := leerJSON(archivo, &filas); err != nil {
				t.Fatalf("%s: %v", archivo, err)
			}
			if m, ok := filas.(map[string]any); ok {
				var overlay any
				if err := leerJSON(filepath.Join(base, "server", "overlay", nombre+".json"), &overlay); err == nil {
					o, _ := overlay.(map[string]any)
					if rows, ok := o["rows"].(map[string]any); ok {
						o = rows
					}
					for k, v := range o {
						if !strings.HasPrefix(k, "_") {
							m[k] = v
						}
					}
				}
			}
			tabla, _ := normalizar(filas).(map[string]any)
			salida[nombre] = tabla
		}
	}
	return salida
}

func leerJSON(ruta string, v any) error {
	raw, err := os.ReadFile(ruta)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// valoresIguales compara dos valores normalizados; los números con la misma
// tolerancia que el auditor de datos (1e-9 relativo).
func valoresIguales(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !valoresIguales(v, w) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || math.Abs(x-y) <= 1e-9*math.Max(math.Abs(x), math.Abs(y)))
	}
	return a == b
}

// TestOraculo_Datos_IgualesAlCliente: ninguna tabla del motor tiene filas de
// más, de menos o distintas de las del cliente.
func TestOraculo_Datos_IgualesAlCliente(t *testing.T) {
	dir := tablasCliente()
	var nombres []string
	for _, sub := range []string{"arm64", "datos"} {
		archivos, _ := filepath.Glob(filepath.Join(dir, sub, "*.json"))
		for _, a := range archivos {
			if n := strings.TrimSuffix(filepath.Base(a), ".json"); !slices.Contains(nombres, n) {
				nombres = append(nombres, n)
			}
		}
	}
	if len(nombres) == 0 {
		t.Skipf("sin las tablas del cliente en %s", dir)
	}
	motor := tablasDelMotorSinCapa(t)
	comparadas := 0
	var fallas []string
	slices.Sort(nombres)
	for _, nombre := range nombres {
		filas, ok := motor[nombre]
		if !ok {
			continue // el motor no la carga
		}
		comparadas++
		cliente := tablaCliente(t, nombre)
		var faltan, sobran, distintas []string
		for k, v := range cliente {
			w, ok := filas[k]
			switch {
			case !ok:
				faltan = append(faltan, k)
			case !valoresIguales(w, v):
				distintas = append(distintas, k)
			}
		}
		for k := range filas {
			if _, ok := cliente[k]; !ok {
				sobran = append(sobran, k)
			}
		}
		if len(faltan)+len(sobran)+len(distintas) > 0 {
			slices.Sort(faltan)
			slices.Sort(sobran)
			slices.Sort(distintas)
			fallas = append(fallas, fmt.Sprintf("%s: faltan %d %v, sobran %d %v, distintas %d %v", nombre,
				len(faltan), faltan[:min(5, len(faltan))], len(sobran), sobran[:min(5, len(sobran))], len(distintas), distintas[:min(5, len(distintas))]))
		}
	}
	if comparadas < 300 {
		t.Errorf("solo %d tablas en los dos lados (la última comparación dio 360)", comparadas)
	}
	if len(fallas) > 0 {
		t.Errorf("%d de %d tablas distintas:\n%s", len(fallas), comparadas, primeras(fallas, 20))
	}
	t.Logf("%d tablas comparadas", comparadas)
}
