package main

import (
	"net"
	"net/http"
	"time"
)

// healthcheck consulta el GET /health de este mismo proceso y devuelve el código de salida:
// 0 si responde 200 y 1 si no responde o responde otra cosa. Existe porque la imagen es distroless
// y no trae curl ni wget; Docker lo ejecuta con `/orchestrator healthcheck`.
func healthcheck(addr string) int {
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
