package gateway

import "testing"

// TestEngine_Gateway_ServerListOnlyItsOwnAddresses fixes that the server
// list hands out only the addresses the gateway was started with, both the
// one the client connects to and the proxy one it retries
// (ConnectionMgr:ConnectByProxy): the game never gets the address of an
// official game server from this gateway.
func TestEngine_Gateway_ServerListOnlyItsOwnAddresses(t *testing.T) {
	gateway := &Gateway{Servers: []Server{
		{ID: 1, Name: "Belfast", Host: "10.0.2.2", Port: 80},
		{ID: 2, Name: "Second", Host: "127.0.0.1", Port: 18080},
	}}
	list := gateway.serverList()
	if len(list) != len(gateway.Servers) {
		t.Fatalf("%d servers listed, want %d", len(list), len(gateway.Servers))
	}
	for i, info := range list {
		want := gateway.Servers[i]
		if info.GetIp() != want.Host || info.GetProxyIp() != want.Host {
			t.Errorf("server %d: address %q, proxy %q, want %q for both", want.ID, info.GetIp(), info.GetProxyIp(), want.Host)
		}
		if info.GetPort() != want.Port || info.GetProxyPort() != want.Port {
			t.Errorf("server %d: port %d, proxy port %d, want %d for both", want.ID, info.GetPort(), info.GetProxyPort(), want.Port)
		}
	}
}
