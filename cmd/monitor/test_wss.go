package main

import (
	"log"
	"os"
	"strings"

	"cex-dex-shadow/internal/feed"
	"github.com/joho/godotenv"
)

func main() {
	log.Println("[Debug] 獨立 HTTP 輪詢測謊程式啟動中...")

	err := godotenv.Load()
	if err != nil {
		log.Println("[Warning] 找不到 .env 檔案")
	}

	// 取得 WSS 網址，並將開頭的 "wss://" 替換為 "https://"
	solanaWssUrl := os.Getenv("HELIUS_WSS_URL") 
	if solanaWssUrl == "" {
		log.Fatal("[Error] WSS_URL 未設定")
	}
	solanaHttpUrl := strings.Replace(solanaWssUrl, "wss://", "https://", 1)

	// 🔥 測試標的：被 WSS 封殺的 Raydium V4 (SOL/USDC) SOL 金庫
	solVault := "DQyrAcCrDXQ7NeoqGgDCZwBvWDcYmFCjPb9BaeQ41ZH"
	
	// 呼叫 HTTP 隔離測試函式
	feed.TestHttpPolling(solanaHttpUrl, solVault)
}