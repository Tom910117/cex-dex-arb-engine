package arbitrage

import (
	"log"
	"strconv"
	"time"
	"math"

	"github.com/adshao/go-binance/v2/futures"
)

func strToFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// StartBinanceStream 啟動具備自動重連能力的通道，並回傳「總遙控器」
func startBinanceStream(state *marketState) chan struct{} {
	// 1. 我們自己打造一把「總遙控器」，用來給 main.go 終止整個重連機制
	masterStopC := make(chan struct{})

	// 2. 開啟一個獨立的 Goroutine 來負責「斷線重連死迴圈」
	go func() {
		symbols := []string{"PUMPUSDT", "SOLUSDT"}

		for {
			log.Println("[Feed] 嘗試連接 Binance 聚合通道...")

			// 向底層請求連線，拿到這一次連線的「掉線警報器(doneC)」與「內部遙控器(innerStopC)」
			doneC, innerStopC, err := futures.WsCombinedBookTickerServe(symbols, func(event *futures.WsBookTickerEvent) {
				switch event.Symbol {
				case "PUMPUSDT":
					state.pumpBid.Store(math.Float64bits(strToFloat(event.BestBidPrice)))
					state.pumpAsk.Store(math.Float64bits(strToFloat(event.BestAskPrice)))
				case "SOLUSDT":
					state.solBid.Store(math.Float64bits(strToFloat(event.BestBidPrice)))
					state.solAsk.Store(math.Float64bits(strToFloat(event.BestAskPrice)))
				}
			}, func(err error) {
				log.Printf("[Feed 網路異常] Binance WS 發生錯誤: %v", err)
			})

			// 如果連線當下就失敗 (例如沒網路)，等 2 秒後重試
			if err != nil {
				log.Printf("[Feed 啟動失敗] %v，2 秒後重試...", err)
				time.Sleep(2 * time.Second)
				continue
			}

			log.Println("[Feed] Binance 連線成功，持續接收報價中！")

			// ==========================================
			// 🛑 核心監聽邏輯：等待斷線，或等待總部下令停止
			// ==========================================
			select {
			case <-masterStopC:
				// 情況 A：總部 (main.go) 按下了總遙控器，表示要優雅關機
				log.Println("[Feed] 收到總部關閉指令，主動斷開 Binance 連線...")
				close(innerStopC) // 按下內部遙控器，讓底層套件斷線
				return            // return 會直接結束這個 Goroutine，徹底停工

			case <-doneC:
				// 情況 B：底層套件發現網路斷了，主動關閉了 doneC 警報器
				log.Println("[Feed] 偵測到連線意外中斷！準備自動重連...")
				time.Sleep(2 * time.Second) // 休息 2 秒避免短時間狂敲幣安伺服器
				// 這裡什麼都不做，select 結束後，就會順著 for 迴圈跑到最上面重新連線！
			}
		}
	}()

	// 3. 採購部把總遙控器上交給總部
	return masterStopC
}