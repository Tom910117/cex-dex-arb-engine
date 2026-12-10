package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"cex-dex-shadow/internal/arbitrage"
	"github.com/joho/godotenv"
)

func main() {
	log.Println("[System] CEX-DEX 影子監控系統啟動中...")

	// 0. 載入 .env 檔案
	err := godotenv.Load()
	if err != nil {
		log.Println("[Warning] 找不到 .env 檔案，將嘗試讀取系統環境變數")
	}

	// 1. 呼叫模組門面，啟動套利系統
	system := arbitrage.Start()

	// ==========================================
	// 🛑 優雅關閉機制 (Graceful Shutdown)
	// ==========================================
	
	// 建立一個通道來接收作業系統的中斷訊號
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	// 主程式會卡在這裡，直到 quit 通道收到訊號
	<-quit

	log.Println("\n[System] 收到終止訊號 (Ctrl+C)，開始執行優雅關閉程序...")
	
	// 2. 呼叫遙控器關閉系統
	system.Shutdown()
	
	log.Println("[System] 系統安全關閉完畢，再會！")
}