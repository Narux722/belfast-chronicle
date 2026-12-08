//go:build !core

package gateway

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/game"
)

// TestLocal_CDN_CarpetaDeLaRotacion: con "rotations", los paquetes de la
// carpeta de la rotación que corre se sirven en lugar de los del mismo nombre
// (uno oficial y uno de los agregados comunes, que sigue agregado), sus filas
// van al archivo de tablas, y otra rotación sirve los suyos sin tocar la
// configuración. Una rotación sin carpeta deja lo común.
func TestLocal_CDN_CarpetaDeLaRotacion(t *testing.T) {
	dir := t.TempDir()
	escribir := func(ruta, cuerpo string) string {
		ruta = filepath.Join(dir, filepath.FromSlash(ruta))
		if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ruta, []byte(cuerpo), 0o644); err != nil {
			t.Fatal(err)
		}
		return ruta
	}
	suma := func(cuerpo string) string {
		s := md5.Sum([]byte(cuerpo))
		return hex.EncodeToString(s[:])
	}
	scripts := escribir("comun/scripts64", "patched scripts")
	pagina := escribir("comun/page_atlas", "the page of the last run")
	escribir("rot/r05/bundles/mainuibanner/temp1", "carousel of r05")
	escribir("rot/r05/bundles/ui/page_atlas", "the page of the r05 run")
	escribir("rot/r05/tables.json", `{"activity_banner": {"9001": {"id": 9001, "pic": "temp1"}, "1": {"time": "stop"}}}`)
	escribir("rot/r06/bundles/mainuibanner/temp1", "carousel of r06, longer")

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "$azhash$") {
			fmt.Fprint(w, "scripts64,10,aaaa\nmainuibanner/temp1,20,bbbb\nmainuibanner/temp2,30,cccc\n")
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	contenido := []byte("belfast-tablas\t2\tstamp\n")
	var hechoPara []string
	var hechoCon []game.ClientRows
	original := serverTablesFile
	serverTablesFile = func(bundles []string, rows game.ClientRows) ([]byte, error) {
		hechoPara = bundles
		hechoCon = append(hechoCon, rows)
		return contenido, nil
	}
	rotacionOriginal := runningRotation
	defer func() { serverTablesFile, runningRotation = original, rotacionOriginal }()

	cfg := filepath.Join(dir, "local_cdn.json")
	// la carpeta de las rotaciones, relativa a la del archivo
	cuerpo := fmt.Sprintf(`{"enabled": true, "upstream": %q, "overrides": {"scripts64": %q, "ui/page_atlas": %q}, "added": ["ui/page_atlas"], "server_tables": "servidor/tablas", "rotations": "rot"}`,
		upstream.URL, scripts, pagina)
	if err := os.WriteFile(cfg, []byte(cuerpo), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{client: http.DefaultClient}
	cargar := func(rotacion string) {
		runningRotation = func() string { return rotacion }
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	defer srv.Close()
	pedir := func(path string) string {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	lista := func(temp1, pagina string) string {
		// los agregados van al final, por nombre
		return fmt.Sprintf("scripts64,15,%s\nmainuibanner/temp1,%d,%s\nmainuibanner/temp2,30,cccc\nservidor/tablas,%d,%s\nui/page_atlas,%d,%s\n",
			suma("patched scripts"), len(temp1), suma(temp1), len(contenido), suma(string(contenido)), len(pagina), suma(pagina))
	}

	cargar("r05")
	if got, want := pedir("/android/hash/$azhash$9$3$397$x"), lista("carousel of r05", "the page of the r05 run"); got != want {
		t.Fatalf("la lista con r05:\n%q\nva\n%q", got, want)
	}
	if got := pedir("/android/resource/" + suma("carousel of r05")); got != "carousel of r05" {
		t.Fatalf("el paquete de r05 por su md5: %q", got)
	}
	if len(hechoCon) != 1 || string(hechoCon[0]["activity_banner"]["9001"]["pic"]) != `"temp1"` || string(hechoCon[0]["activity_banner"]["1"]["time"]) != `"stop"` {
		t.Fatalf("el archivo de tablas no recibió las filas de r05: %v", hechoCon)
	}
	if strings.Join(hechoPara, " ") != "mainuibanner/temp1 scripts64 ui/page_atlas" {
		t.Fatalf("paquetes para el archivo de tablas: %v", hechoPara)
	}
	// pedir no relee los archivos: la carpeta no cambió
	c.mu.Lock()
	cambio := c.signature() != c.sig
	c.mu.Unlock()
	if cambio {
		t.Fatal("con la carpeta de la rotación, cada pedido volvería a leer los paquetes")
	}
	nombres, filas, err := LocalCDNClient()
	if err != nil || strings.Join(nombres, " ") != "mainuibanner/temp1 scripts64 ui/page_atlas" || len(filas["activity_banner"]) != 2 {
		t.Fatalf("LocalCDNClient: %v %v %v", nombres, filas, err)
	}

	// otra rotación: sus paquetes, la página común de vuelta y otro archivo de tablas (sin filas)
	cargar("r06")
	if got, want := pedir("/android/hash/$azhash$9$3$397$x"), lista("carousel of r06, longer", "the page of the last run"); got != want {
		t.Fatalf("la lista con r06:\n%q\nva\n%q", got, want)
	}
	if len(hechoCon) != 2 || len(hechoCon[1]) != 0 {
		t.Fatalf("el archivo de tablas de r06: hecho %d veces, con %v", len(hechoCon), hechoCon)
	}

	// una rotación sin carpeta, y el calendario oficial: lo común
	for _, rotacion := range []string{"r07", ""} {
		cargar(rotacion)
		got := pedir("/android/hash/$azhash$9$3$397$x")
		want := fmt.Sprintf("scripts64,15,%s\nmainuibanner/temp1,20,bbbb\nmainuibanner/temp2,30,cccc\nservidor/tablas,%d,%s\nui/page_atlas,%d,%s\n",
			suma("patched scripts"), len(contenido), suma(string(contenido)), len("the page of the last run"), suma("the page of the last run"))
		if got != want {
			t.Fatalf("la lista con la rotación %q:\n%q\nva\n%q", rotacion, got, want)
		}
	}

	// unas filas que no son JSON: la carga falla y lo dice
	escribir("rot/r05/tables.json", `{"activity_banner": `)
	runningRotation = func() string { return "r05" }
	c.mu.Lock()
	err = c.load()
	c.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "tables.json") {
		t.Fatalf("filas rotas: %v", err)
	}
}
