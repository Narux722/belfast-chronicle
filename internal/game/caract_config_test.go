//go:build !core

package game

// Carga de los JSON de la capa:
// cada función en sus cuatro estados.
//
//   - encendido: el JSON real con "enabled": true;
//   - apagado: el JSON real con "enabled": false;
//   - ausente: sin el archivo;
//   - roto: un JSON con un error de sintaxis.
//
// Apagado, ausente y roto dejan la función apagada; roto, además, con su
// error (devuelto por el cargador, que loadGameData registra como
// "LocalConfig", o registrado por el propio cargador).


var jsonRoto = texto(`{"enabled": tru`)

