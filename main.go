package main

import (
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
)

func main() {
	// Загружаем конфигурацию из config.yaml (значения по умолчанию — если файла нет).
	if err := LoadConfig("config.yaml"); err != nil {
		log.Fatalf("config: %v", err)
	}

	initFieldsOnBoard()

	http.HandleFunc("/", initGameHandler)
	http.HandleFunc("/game/state/", getGameStateHandler)

	// Статика отдаётся из каталога, указанного в конфиге.
	fs := http.FileServer(http.Dir(AppConfig.Server.StaticDir))
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	log.Printf("open in browser http://127.0.0.1:%s", AppConfig.Server.ListenAddr)

	log.Printf("use command to profile: go tool pprof [binary] http://127.0.0.1:%s/debug/pprof/profile", AppConfig.Server.PprofAddr)

	InitDB()

	addr := fmt.Sprintf(":%s", AppConfig.Server.ListenAddr)
	err := http.ListenAndServe(addr, nil)
	if err != nil {
		log.Fatal(err)
	}
}
