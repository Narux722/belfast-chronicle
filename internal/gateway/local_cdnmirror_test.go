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
	"sync/atomic"
	"testing"
)

// cdnDePrueba arma un CDN local con esa configuración (el JSON sin la llave
// de cierre ni "enabled") delante de un CDN oficial de mentira y devuelve
// cómo pedirle y cuántos pedidos llegaron al oficial.
func cdnDePrueba(t *testing.T, oficial http.HandlerFunc, config string) (pedir func(path string, rango string) (int, string), alOficial *atomic.Int64, cortar func()) {
	t.Helper()
	alOficial = &atomic.Int64{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		alOficial.Add(1)
		oficial(w, r)
	}))
	t.Cleanup(upstream.Close)
	cfg := filepath.Join(t.TempDir(), "local_cdn.json")
	body := fmt.Sprintf(`{"enabled": true, "upstream": %q%s}`, upstream.URL, config)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{client: http.DefaultClient}
	c.mu.Lock()
	err := c.load()
	c.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	t.Cleanup(srv.Close)
	pedir = func(path, rango string) (int, string) {
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if rango != "" {
			req.Header.Set("Range", rango)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	return pedir, alOficial, upstream.Close
}

func md5De(texto string) string {
	sum := md5.Sum([]byte(texto))
	return hex.EncodeToString(sum[:])
}

// TestLocal_CDN_Espejo: con "mirror", la lista y el paquete que el CDN
// oficial sirvió una vez quedan guardados y se vuelven a servir sin pedírselos
// de nuevo, también con el oficial cortado; lo que nunca se bajó sigue
// necesitando al oficial.
func TestLocal_CDN_Espejo(t *testing.T) {
	const paquete = "the official bundle"
	const lista = "ui/algo,19,xx\n"
	suma := md5De(paquete)
	espejo := filepath.Join(t.TempDir(), "espejo")
	pedir, alOficial, cortar := cdnDePrueba(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/hash/$azhash$9$3$397$x"):
			fmt.Fprint(w, lista)
		case strings.HasSuffix(r.URL.Path, "/resource/"+suma):
			// el juego pide con Range: bytes=0- y el CDN contesta 206 con todo
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(paquete)-1, len(paquete)))
			w.WriteHeader(http.StatusPartialContent)
			fmt.Fprint(w, paquete)
		case strings.HasSuffix(r.URL.Path, "/resource/"+md5De("otro contenido")):
			fmt.Fprint(w, "no es lo que dice su nombre")
		default:
			http.NotFound(w, r)
		}
	}, fmt.Sprintf(`, "mirror": %q`, espejo))

	if estado, cuerpo := pedir("/android/hash/$azhash$9$3$397$x", ""); estado != 200 || cuerpo != lista {
		t.Fatalf("la lista, la primera vez: %d %q", estado, cuerpo)
	}
	if estado, cuerpo := pedir("/android/resource/"+suma, "bytes=0-"); estado != 206 || cuerpo != paquete {
		t.Fatalf("el paquete, la primera vez: %d %q", estado, cuerpo)
	}
	if n := alOficial.Load(); n != 2 {
		t.Fatalf("pedidos al oficial la primera vez: %d, van 2", n)
	}
	guardado, err := os.ReadFile(filepath.Join(espejo, "android", "resource", suma))
	if err != nil || string(guardado) != paquete {
		t.Fatalf("el paquete no quedó en el espejo: %v %q", err, guardado)
	}

	// un paquete cuyo contenido no es el de su nombre no se guarda
	otro := md5De("otro contenido")
	pedir("/android/resource/"+otro, "bytes=0-")
	if _, err := os.Stat(filepath.Join(espejo, "android", "resource", otro)); err == nil {
		t.Fatal("se guardó un paquete con otro contenido que el de su md5")
	}
	antes := alOficial.Load()

	// la segunda vez sale del espejo, sin pedirle nada al oficial
	if estado, cuerpo := pedir("/android/hash/$azhash$9$3$397$x", ""); estado != 200 || cuerpo != lista {
		t.Fatalf("la lista, del espejo: %d %q", estado, cuerpo)
	}
	if estado, cuerpo := pedir("/android/resource/"+suma, "bytes=0-"); (estado != 200 && estado != 206) || cuerpo != paquete {
		t.Fatalf("el paquete, del espejo: %d %q", estado, cuerpo)
	}
	if n := alOficial.Load(); n != antes {
		t.Fatalf("con la lista y el paquete en el espejo se le pidió igual al oficial (%d pedidos más)", n-antes)
	}

	// y con el oficial cortado
	cortar()
	if estado, cuerpo := pedir("/android/hash/$azhash$9$3$397$x", ""); estado != 200 || cuerpo != lista {
		t.Fatalf("la lista, con el oficial cortado: %d %q", estado, cuerpo)
	}
	if estado, cuerpo := pedir("/android/resource/"+suma, ""); estado != 200 || cuerpo != paquete {
		t.Fatalf("el paquete, con el oficial cortado: %d %q", estado, cuerpo)
	}
	if estado, _ := pedir("/android/resource/"+md5De("nunca bajado"), ""); estado != http.StatusBadGateway {
		t.Fatalf("un paquete que no está en el espejo, con el oficial cortado: %d, va 502", estado)
	}
}

// TestLocal_CDN_EspejoConParches: sobre la lista guardada en el espejo van
// igual las líneas de los paquetes parcheados.
func TestLocal_CDN_EspejoConParches(t *testing.T) {
	dir := t.TempDir()
	parche := filepath.Join(dir, "scripts64")
	if err := os.WriteFile(parche, []byte("patched scripts"), 0o644); err != nil {
		t.Fatal(err)
	}
	espejo := filepath.Join(dir, "espejo")
	lista := filepath.Join(espejo, "android", "hash", "$azhash$9$3$397$x")
	if err := os.MkdirAll(filepath.Dir(lista), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lista, []byte("scripts64,10,aaaa\nui/algo,19,xx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pedir, alOficial, _ := cdnDePrueba(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		fmt.Sprintf(`, "mirror": %q, "overrides": {"scripts64": %q}`, espejo, parche))
	quiero := fmt.Sprintf("scripts64,15,%s\nui/algo,19,xx\n", md5De("patched scripts"))
	if estado, cuerpo := pedir("/android/hash/$azhash$9$3$397$x", ""); estado != 200 || cuerpo != quiero {
		t.Fatalf("la lista del espejo con el parche: %d %q, va %q", estado, cuerpo, quiero)
	}
	if n := alOficial.Load(); n != 0 {
		t.Fatalf("se le pidió al oficial una lista que está en el espejo (%d pedidos)", n)
	}
}

// TestLocal_CDN_ArchivosDelCliente: con "client_files", un paquete de la
// carpeta de archivos de un cliente se sirve por su md5 sin pedírselo al
// oficial; uno cuyo contenido no es el que dice su lista no se sirve.
func TestLocal_CDN_ArchivosDelCliente(t *testing.T) {
	archivos := filepath.Join(t.TempDir(), "files")
	poner := func(nombre, contenido string) {
		ruta := filepath.Join(archivos, "AssetBundles", filepath.FromSlash(nombre))
		if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ruta, []byte(contenido), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const bueno, cambiado = "a bundle the client downloaded", "changed after it was listed!!"
	poner("ui/bueno", bueno)
	poner("painting/cambiado", cambiado)
	listas := map[string]string{
		"hashes.csv":          fmt.Sprintf("ui/bueno,%d,%s\r\nui/falta,5,%s\r\n", len(bueno), md5De(bueno), md5De("falta")),
		"hashes-painting.csv": fmt.Sprintf("painting/cambiado,%d,%s\n", len(cambiado), md5De("lo que decía la lista........")),
	}
	for nombre, texto := range listas {
		if err := os.WriteFile(filepath.Join(archivos, nombre), []byte(texto), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pedir, alOficial, _ := cdnDePrueba(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		fmt.Sprintf(`, "client_files": %q`, archivos))

	if estado, cuerpo := pedir("/android/resource/"+md5De(bueno), "bytes=0-"); (estado != 200 && estado != 206) || cuerpo != bueno {
		t.Fatalf("un paquete de los archivos del cliente: %d %q", estado, cuerpo)
	}
	if n := alOficial.Load(); n != 0 {
		t.Fatalf("se le pidió al oficial un paquete que está en los archivos del cliente (%d pedidos)", n)
	}
	for _, suma := range []string{md5De("lo que decía la lista........"), md5De("falta")} {
		if estado, cuerpo := pedir("/android/resource/"+suma, ""); estado == 200 && cuerpo != "" {
			t.Fatalf("se sirvió un paquete que no tiene ese md5 o no está: %q", cuerpo)
		}
	}
	if n := alOficial.Load(); n != 2 {
		t.Fatalf("lo que los archivos del cliente no tienen bien va al oficial: %d pedidos, van 2", n)
	}
}
