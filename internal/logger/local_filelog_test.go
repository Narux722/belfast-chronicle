//go:build !core

package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hoyArchivo(dir, prefijo string, parte int) string {
	nombre := prefijo + time.Now().Format(time.DateOnly)
	if parte > 1 {
		nombre += "-" + string(rune('0'+parte))
	}
	return filepath.Join(dir, nombre+".log")
}

// TestLocal_ServerLog_ArchivoSinColores: cada línea del log va también al
// archivo del día, sin los colores de la consola, y un ERROR se escribe en el
// acto (sin esperar al vaciado de cada segundo).
func TestLocal_ServerLog_ArchivoSinColores(t *testing.T) {
	dir := t.TempDir()
	if err := StartFileLog(FileLogConfig{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	defer CloseFileLog()
	WithFields("Prueba", FieldValue("a", 1)).Info("hola")
	LogEvent("Server", "Run", "algo falló", LOG_LEVEL_ERROR)
	datos, err := os.ReadFile(hoyArchivo(dir, "belfast-", 1))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(datos), "| ERROR | Server/Run | event=Run | algo falló") {
		t.Errorf("el ERROR no está en el archivo antes del vaciado:\n%s", datos)
	}
	CloseFileLog()
	datos, _ = os.ReadFile(hoyArchivo(dir, "belfast-", 1))
	texto := string(datos)
	if !strings.Contains(texto, "| INFO | Prueba | a=1 | hola") {
		t.Errorf("falta la línea INFO:\n%s", texto)
	}
	if strings.Contains(texto, "\x1b[") {
		t.Errorf("el archivo tiene códigos de color:\n%q", texto)
	}
}

// TestLocal_ServerLog_RotaPorTamano: al llegar al tope, el día sigue en -2; un
// reinicio el mismo día sigue en la última parte.
func TestLocal_ServerLog_RotaPorTamano(t *testing.T) {
	dir := t.TempDir()
	if err := StartFileLog(FileLogConfig{Dir: dir, MaxFileMB: 1}); err != nil {
		t.Fatal(err)
	}
	actual := fileLog.Load()
	actual.mu.Lock()
	actual.written = 1 << 20
	actual.mu.Unlock()
	WithFields("Prueba").Info("después del tope")
	CloseFileLog()
	datos, err := os.ReadFile(hoyArchivo(dir, "belfast-", 2))
	if err != nil || !strings.Contains(string(datos), "después del tope") {
		t.Fatalf("la línea no pasó a la parte 2: %v %q", err, datos)
	}
	if err := StartFileLog(FileLogConfig{Dir: dir, MaxFileMB: 1}); err != nil {
		t.Fatal(err)
	}
	WithFields("Prueba").Info("reinicio")
	CloseFileLog()
	datos, _ = os.ReadFile(hoyArchivo(dir, "belfast-", 2))
	if !strings.Contains(string(datos), "reinicio") {
		t.Errorf("el reinicio no siguió en la parte 2: %q", datos)
	}
}

// TestLocal_ServerLog_Poda: se borran los archivos propios de más de
// keep_days días; los de otro servidor en la misma carpeta (el de prueba,
// belfast-18080-) no se tocan.
func TestLocal_ServerLog_Poda(t *testing.T) {
	dir := t.TempDir()
	viejo := time.Now().AddDate(0, 0, -40)
	propio := filepath.Join(dir, "belfast-"+viejo.Format(time.DateOnly)+".log")
	ajeno := filepath.Join(dir, "belfast-18080-"+viejo.Format(time.DateOnly)+".log")
	for _, p := range []string{propio, ajeno} {
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, viejo, viejo); err != nil {
			t.Fatal(err)
		}
	}
	if err := StartFileLog(FileLogConfig{Dir: dir, KeepDays: 30}); err != nil {
		t.Fatal(err)
	}
	CloseFileLog()
	if _, err := os.Stat(propio); !os.IsNotExist(err) {
		t.Errorf("el archivo propio de hace 40 días sigue: %v", err)
	}
	if _, err := os.Stat(ajeno); err != nil {
		t.Errorf("se borró el archivo del otro servidor: %v", err)
	}
}

// TestLocal_ServerLog_ApagadoNoEscribe: sin StartFileLog, el log no crea nada.
func TestLocal_ServerLog_ApagadoNoEscribe(t *testing.T) {
	CloseFileLog()
	WithFields("Prueba").Info("sin archivo")
	if fileLog.Load() != nil {
		t.Error("el log a archivo quedó prendido")
	}
}
