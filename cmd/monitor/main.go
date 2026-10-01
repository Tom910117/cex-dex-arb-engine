package main

import (
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"cex-dex-shadow/internal/engine"
	"cex-dex-shadow/internal/feed"
	"cex-dex-shadow/internal/types"
	"github.com/joho/godotenv"
)

func main() {
	log.Println("[System] CEX-DEX 影子監控系統啟動中...")

	// 0. 載入 .env 檔案
	err := godotenv.Load()
	if err != nil {
		log.Println("[Warning] 找不到 .env 檔案，將嘗試讀取系統環境變數")
	}

	// 1. 實體化共用記憶體 (無鎖公佈欄)
	state := types.NewMarketState()

	log.Println("[System] 正在初始化神表與微積分引擎...")
	godTables := engine.BuildPrecomputedTables()

	// 2. 啟動感知層 (Layer 1) - Binance CEX
	log.Println("[System] 正在接通 Binance 報價管線...")
	binanceStopC := feed.StartBinanceStream(state)

	// 3. 啟動感知層 (Layer 1) - Solana DEX
	log.Println("[System] 正在接通 Solana 金庫監聽管線...")
	solanaWssUrl := os.Getenv("HELIUS_WSS_URL")
	if solanaWssUrl == "" {
		log.Fatal("[Error] HELIUS_WSS_URL 未設定，請檢查 .env 檔案")
	}
	
	// Raydium PUMP/USDC 池子的真實 Vault 地址
	PumpVault := "8TqK4PL3x7zWR2dNinr1LMi8Uf4vTRSFE2Ev1yYW9bhC" // PUMP 金庫
	UsdcVault := "68Vdm7mQJ7RBxWioLVEUXbeTTpTtyiR1CL9vLRxmdr8t" // USDC 金庫

	// WIF 是 6 位小數，SOL 是 9 位小數
	// (這裡借用 state.UsdcPool 來存 WIF，不影響測試)
	solanaPumpStopC := feed.StartVaultStream(solanaWssUrl, PumpVault, 6, &state.PumpPool)
	solanaUsdcStopC := feed.StartVaultStream(solanaWssUrl, UsdcVault, 6, &state.UsdcPool)

	// 5. 啟動大腦層 (Layer 2) - 注入煞車開關、無鎖公佈欄與神表
	var stopEngine atomic.Bool
	// 注意：StartCalculator 內部已經封裝了 go func()，所以這裡不加 go
	engine.StartCalculator(&stopEngine, state, godTables)

	// ==========================================
	// 🛑 優雅關閉機制 (Graceful Shutdown)
	// ==========================================
	
	// 建立一個通道來接收作業系統的中斷訊號
	quit := make(chan os.Signal, 1)
	
	// 告訴系統：當使用者按下 Ctrl+C (SIGINT) 或系統發出終止訊號 (SIGTERM) 時，通知這個 quit 通道
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	// 主程式會卡在這裡，直到 quit 通道收到訊號
	<-quit

	log.Println("\n[System] 收到終止訊號 (Ctrl+C)，開始執行優雅關閉程序...")
	
	// 🛑 5. 使用遙控器：關閉通道，觸發所有底層 WebSocket 斷線與記憶體清理
	log.Println("[System] 正在切斷 Binance 與 Solana 伺服器連線...")
	stopEngine.Store(true)
	close(binanceStopC)
	close(solanaPumpStopC)
	close(solanaUsdcStopC)
	
	// 模擬等待網路封包送出與資源釋放的時間
	time.Sleep(1 * time.Second) 
	log.Println("[System] 系統安全關閉完畢，再會！")
}