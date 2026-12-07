//go:build !core

package game

import (
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Mapas_SinCupos: apagada (map_quotas.json), los cupos del motor;
// prendida, ni los cuenta ni los aplica.
func TestLocal_Mapas_SinCupos(t *testing.T) {
	if err := conConfig(t, mapQuotasFile, texto(`{"enabled": false}`), loadMapQuotas); err != nil {
		t.Fatal(err)
	}
	cuposDelDia(t, func(rechazoDificil func() string, alEntrar func() *protobuf.SC_13201) {
		if err := conConfig(t, mapQuotasFile, texto(`{"enabled": true}`), loadMapQuotas); err != nil {
			t.Fatal(err)
		}
		if r := rechazoDificil(); r != "" {
			t.Errorf("capa prendida: rechazada (%s)", r)
		}
		capa := alEntrar()
		if capa.GetEliteExpeditionCount() != 0 || len(capa.GetChapterCountList()) != 0 {
			t.Errorf("capa prendida: elite %d, capítulos %v; se esperaba nada usado", capa.GetEliteExpeditionCount(), capa.GetChapterCountList())
		}
	})
}

// TestLocal_Config_ClaveMalEscrita: una clave que la configuración no tiene
// (un error de tipeo) deja la función apagada y el cargador lo dice, como un
// error de sintaxis; las claves de nota ("_comment") pasan.
func TestLocal_Config_ClaveMalEscrita(t *testing.T) {
	if err := conConfig(t, mapQuotasFile, texto(`{"_comment": "una nota", "enabled": true}`), loadMapQuotas); err != nil || !mapQuotasLifted() {
		t.Fatalf("con una nota: %v, prendida %v", err, mapQuotasLifted())
	}
	err := conConfig(t, mapQuotasFile, texto(`{"enabled": true, "enabeld": true}`), loadMapQuotas)
	if err == nil || !strings.Contains(err.Error(), "enabeld") {
		t.Errorf("clave mal escrita: %v, se esperaba el error con su nombre", err)
	}
	if mapQuotasLifted() {
		t.Error("con una clave mal escrita la función quedó prendida")
	}
}
