package arbitrage

import (
	"log"
	"os"
	"sync/atomic"
	"time"

	"github.com/smarty/go-disruptor"
)

// SystemHandle 是暴露給外部的主機板遙控器
type SystemHandle struct {
	stopEngine      *atomic.Bool
	binanceStopC    chan struct{}
	solanaPumpStopC chan struct{}
	solanaUsdcStopC chan struct{}
	disruptor       disruptor.Disruptor // 新增：保留 Disruptor 的指標以便關機
}

// Start 啟動整個套利子系統
func Start() *SystemHandle {
	log.Println("[Arbitrage] 正在初始化神表與無鎖公佈欄...")
	state := newMarketState()
	godTables := buildPrecomputedTables()

	log.Println("[Arbitrage] 正在接通 Binance 與 Solana 管線...")
	binanceStopC := startBinanceStream(state)

	solanaWssUrl := os.Getenv("HELIUS_WSS_URL")
	if solanaWssUrl == "" {
		log.Fatal("[Error] HELIUS_WSS_URL 未設定")
	}

	pumpVault := "8TqK4PL3x7zWR2dNinr1LMi8Uf4vTRSFE2Ev1yYW9bhC"
	usdcVault := "68Vdm7mQJ7RBxWioLVEUXbeTTpTtyiR1CL9vLRxmdr8t"

	solanaPumpStopC := startVaultStream(solanaWssUrl, pumpVault, 6, &state.pumpPool)
	solanaUsdcStopC := startVaultStream(solanaWssUrl, usdcVault, 6, &state.usdcPool)

	log.Println("[Arbitrage] 啟動極速 Disruptor 派單管線...")
	// 建立雙邊消費者實體，這裡可以注入 API Keys
	cexWorker := &cexExecutor{}
	dexWorker := &dexExecutor{}

	// 組裝 Disruptor
	myDisruptor, err := disruptor.New(
		disruptor.Options.BufferCapacity(orderBufferSize),
		disruptor.Options.WriterCount(1),
		// 將 cexWorker 和 dexWorker 放進同一個 Group，讓它們平行同時收到相同的訊號
		disruptor.Options.NewHandlerGroup(cexWorker, dexWorker),
	)
	if err != nil {
		log.Fatalf("[Error] Disruptor 啟動失敗: %v", err)
	}

	// 啟動 Disruptor 的背景調度執行緒
	go myDisruptor.Listen()

	log.Println("[Arbitrage] 啟動大腦層計算引擎...")
	var stopEngine atomic.Bool
	startCalculator(&stopEngine, state, godTables, myDisruptor)

	return &SystemHandle{
		stopEngine:      &stopEngine,
		binanceStopC:    binanceStopC,
		solanaPumpStopC: solanaPumpStopC,
		solanaUsdcStopC: solanaUsdcStopC,
		disruptor:       myDisruptor,
	}
}

// Shutdown 執行優雅關閉，隱藏具體的通道細節
func (s *SystemHandle) Shutdown() {
	log.Println("[Arbitrage] 正在切斷 Binance 與 Solana 伺服器連線...")
	s.stopEngine.Store(true)
	close(s.binanceStopC)
	close(s.solanaPumpStopC)
	close(s.solanaUsdcStopC)

	// 關閉 Disruptor，停止工人運作
	_ = s.disruptor.Close()

	// 模擬等待網路封包送出與資源釋放的時間
	time.Sleep(1 * time.Second)
	log.Println("[Arbitrage] 系統安全關閉完畢。")
}
