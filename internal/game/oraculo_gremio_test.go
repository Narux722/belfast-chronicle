package game

// Oráculos del gremio.

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// suministrosCliente es Guild:getSupplyCnt (model/vo/guild/guild.lua): los
// días de suministros que el cliente cree que el miembro puede cobrar, y por
// los que manda CS_62009 (guildgetsupplyawardcommand.lua). Usa:
//   - getSupplyStartTime: max(fin − guild_award_duration + 1, el día en que
//     entró), con GuildMember:GetJoinZeroTime = TimeMgr:GetNextTimeByTimeStamp,
//     que es la medianoche que empezó ese día (GetTimeToNextTime − 86400);
//   - el tope GuildConst.MAX_SUPPLY_CNT = 3.
func suministrosCliente(fin, finAnterior, cobro, entrada, ahora, duracion int64) int64 {
	t := ahora
	if fin > 0 {
		t = min(fin, ahora)
	}
	diaEntrada := startOfDay(time.Unix(entrada, 0)).Unix()
	inicio := max(fin-duracion+1, diaEntrada)
	var n int64
	if cobro == 0 || inicio > cobro {
		n = int64(math.Ceil(float64(t-inicio) / 86400))
	} else {
		n = int64(math.Floor(float64(max(0, t-cobro)) / 86400))
	}
	if finAnterior > 0 && finAnterior > cobro && diaEntrada <= finAnterior {
		base := cobro
		if cobro <= 0 {
			base = diaEntrada
		}
		n += int64(math.Ceil(float64(finAnterior-base) / 86400))
	}
	return min(n, 3)
}

// TestOraculo_Gremio_DiasDeSuministros: guildSupplyCount tiene que dar lo
// mismo que Guild:getSupplyCnt. Si el cliente cuenta más, manda CS_62009,
// recibe 1 y lo vuelve a mandar en cada visita (el reply=62010 result=1 del
// log); si cuenta menos, no deja cobrar lo que el servidor daría.
func TestOraculo_Gremio_DiasDeSuministros(t *testing.T) {
	if guildSupplyMax != 3 {
		t.Errorf("guildset guild_award_max = %d, el cliente usa GuildConst.MAX_SUPPLY_CNT = 3", guildSupplyMax)
	}
	d := int64(guildSupplyDuration)
	dia := startOfDay(fecha(2026, 12, 1, 12, 0)).Unix()
	const h = 3600
	entradas := []int64{dia - 30*86400 + 5*h, dia - 2*86400 + 20*h}
	var compras []int64 // cuándo empezó la compra en curso (0: ninguna)
	for _, desplazo := range []int64{-10, -5, -3, -1, 0} {
		compras = append(compras, dia+desplazo*86400+13*h)
	}
	compras = append(compras, 0)
	var distintos []string
	casos := 0
	for _, entrada := range entradas {
		for _, compra := range compras {
			fin := int64(0)
			if compra > 0 {
				fin = compra + d
			}
			for _, anterior := range []int64{0, dia - 12*86400 + 9*h} {
				if anterior > 0 && compra > 0 && anterior > compra {
					continue
				}
				// cobro: nunca, ayer a la medianoche (el cliente guarda la del día
				// en que cobró) o al terminar la compra anterior
				for _, cobro := range []int64{0, dia - 86400, anterior} {
					for _, horas := range []int64{1, 12, 23, 24 + 2, 48 + 5} {
						ahora := dia + horas*h
						if compra > ahora || entrada > ahora || cobro > ahora {
							continue
						}
						casos++
						want := suministrosCliente(fin, anterior, cobro, entrada, ahora, d)
						logistica := db.GuildLogistic{BenefitFinishTime: uint32(fin), LastBenefitFinishTime: uint32(anterior)}
						miembro := db.GuildMember{JoinTime: uint32(entrada)}
						got := int64(guildSupplyCount(logistica, miembro, uint32(cobro), time.Unix(ahora, 0)))
						if got != want {
							distintos = append(distintos, fmt.Sprintf("entrada %s, compra %s, anterior %s, cobro %s, ahora %s: motor %d, cliente %d",
								fmtT(entrada), fmtT(compra), fmtT(anterior), fmtT(cobro), fmtT(ahora), got, want))
						}
					}
				}
			}
		}
	}
	if casos == 0 {
		t.Fatal("ningún caso")
	}
	for i, d := range distintos {
		if i == 15 {
			t.Errorf("... y %d más", len(distintos)-15)
			break
		}
		t.Error(d)
	}
	if len(distintos) > 0 {
		t.Errorf("%d de %d casos distintos", len(distintos), casos)
	}
}

func fmtT(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).In(time.UTC).Format("01-02 15h")
}
