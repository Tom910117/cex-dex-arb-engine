package arbitrage

import (
	"context"
	"encoding/binary"
	"log"
	"sync/atomic"
	"time"
	"math"

	"github.com/gagliardetto/solana-go"
	"github.com/gagliardetto/solana-go/rpc"
	"github.com/gagliardetto/solana-go/rpc/ws"
)

// StartVaultStream 啟動 DEX 金庫庫存監聽，並回傳總遙控器
// rpcWssUrl: RPC WSS 節點網址
// vaultAddress: 目標 Token Vault (金庫) 地址
// decimals: 代幣小數點位數 (USDC=6, SOL=9)
// targetState: 大腦公佈欄的 atomic.Value
func startVaultStream(rpcWssUrl string, vaultAddress string, decimals int, targetState *atomic.Uint64) chan struct{} {
	masterStopC := make(chan struct{})
	pubkey := solana.MustPublicKeyFromBase58(vaultAddress)
	
	// 計算小數點除數
	divisor := 1.0
	for i := 0; i < decimals; i++ {
		divisor *= 10.0
	}

	go func() { // 啟動主背景監聽器
		for { // 外層無限迴圈：負責網路斷線時的極速重連
			log.Printf("[Solana Feed] 嘗試連接 WebSocket 監聽金庫: %s...", vaultAddress[:8])
			
			client, err := ws.Connect(context.Background(), rpcWssUrl)
			if err != nil {
				log.Printf("[Solana Feed] 連線失敗: %v，2秒後重試...", err)
				time.Sleep(2 * time.Second)
				continue
			}

			sub, err := client.AccountSubscribeWithOpts(
				pubkey,
				rpc.CommitmentConfirmed, // 第一時間攔截
				solana.EncodingBase64,   // 二進制 Base64 編碼
			)
			if err != nil {
				log.Printf("[Solana Feed] 訂閱失敗: %v", err)
				client.Close()
				time.Sleep(2 * time.Second)
				continue
			}

			log.Printf("[Solana Feed] ⚡ 金庫 %s 監聽管線已接通！", vaultAddress[:8])

			// 💡 魔法引信：創造一個與 masterStopC 連動的生命週期 (Context)
			ctx, cancel := context.WithCancel(context.Background())
			
			// 啟動一個「微型平行宇宙」專門盯著關機按鈕
			go func() {
				select {
				case <-masterStopC: // 如果總部下令關機
					cancel()        // 拉動引信，炸毀下方的 ctx
				case <-ctx.Done():  // 如果是網路斷線導致迴圈結束，自然清理此 Goroutine
					return
				}
			}()

			// 內層接收迴圈 (完全不需再寫 select 或 stopC)
			innerLoop:
			for {
				// 程式會死死卡在這裡等待。
				// 解鎖條件 1: 節點傳來新報價。
				// 解鎖條件 2: 上面的微型 Goroutine 執行了 cancel()。
				// 解鎖條件 3: 網路意外中斷。
				got, err := sub.Recv(ctx) 
				if err != nil {
					// 發生 2 或 3 的情況，直接跳出內層迴圈
					log.Printf("[Solana Feed] 監聽中斷 (%v)，準備清理連線...", err)
					break innerLoop 
				}
				
				// ==========================================
				//  高頻解碼黑魔法 (條件 1 發生)
				// ==========================================
				data := got.Value.Data.GetBinary()
				if len(data) >= 72 {
					// 從記憶體第 64~71 byte 抽出 uint64 餘額
					rawAmount := binary.LittleEndian.Uint64(data[64:72])
					realAmount := float64(rawAmount) / divisor
					
					// 無鎖寫入大腦
					targetState.Store(math.Float64bits(realAmount))
					
				}
			}
			
			// 清理戰場 (無論是主動關機還是被動斷線，都會走到這裡)
			cancel()          // 確保微型 Goroutine 被釋放
			sub.Unsubscribe() // 通知 RPC 取消訂閱
			client.Close()    // 物理切斷 TCP

			// 判斷是誰觸發的斷線
			select {
			case <-masterStopC:
				log.Printf("[Solana Feed] 收到關機指令，管線 %s 徹底關閉。", vaultAddress[:8])
				return // 真正結束這個背景水管
			default:
				log.Printf("[Solana Feed] 網路異常，休眠 1 秒後重啟連線...")
				time.Sleep(1 * time.Second) // 避免無意義的瘋狂重連
			}
		}
	}()

	return masterStopC
}

// 🛑 隔離測試專用：驗證 HTTP 輪詢是否能繞過 WSS 黑名單，成功抓取高頻金庫餘額
func TestHttpPolling(rpcHttpUrl string, vaultAddress string) {
	pubkey := solana.MustPublicKeyFromBase58(vaultAddress)
	
	// HTTP 客戶端，不是 WebSocket！
	rpcClient := rpc.New(rpcHttpUrl)
	
	// 設定定時器：每 800 毫秒主動發起一次 HTTP 請求
	ticker := time.NewTicker(800 * time.Millisecond)
	defer ticker.Stop()

	log.Printf("[HTTP Test] ⚡ 開始對金庫 %s 進行 HTTP 狂暴輪詢...", vaultAddress[:8])

	for range ticker.C { // 外圈 for 迴圈，時間一到就發請求
		// 主動去拉取 (Pull) 單次帳戶狀態
		resp, err := rpcClient.GetAccountInfoWithOpts(context.Background(), pubkey, &rpc.GetAccountInfoOpts{
			Commitment: rpc.CommitmentProcessed,
			Encoding:   solana.EncodingBase64,
		})

		if err != nil {
			log.Printf("[HTTP Test] 請求失敗: %v", err)
			continue
		}

		if resp != nil && resp.Value != nil {
			data := resp.Value.Data.GetBinary()
			if len(data) >= 72 {
				// 從第 64~71 byte 抽出餘額
				rawAmount := binary.LittleEndian.Uint64(data[64:72])
				log.Printf("[HTTP Test] 💰 成功抓取最新餘額！原始數據: %d", rawAmount)
			}
		} else {
			log.Printf("[HTTP Test] 收到空資料")
		}
	}
}