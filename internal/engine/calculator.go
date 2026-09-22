package engine

import (
	"fmt"
	"log"
	"math"
	"time"

	"cex-dex-shadow/internal/types"
)

// StartCalculator 接收公佈欄的指標，啟動無鎖 AMM 數學引擎
func StartCalculator(state *types.MarketState) {
	log.Println("[Engine] 大腦層計算引擎已啟動，加載 AMM 恆定乘積定價模型...")

	go func() {
		// 紀錄上一次的狀態，用來過濾重複的數據，避免重複計算
		var lastPumpBid, lastPumpAsk float64
		var lastUsdcPool, lastPumpPool float64

		// 總手續費摩擦 (f): CEX(0.04%) + DEX(0.25%) + 微小滑點緩衝 = 0.003
		fee := 0.003 

		// 模擬從 Solana RPC 取得的當下網路基礎小費 g_L (單位: USDC 價值)
		// 論文前提：只有當最大毛利 > g_L 時，套利者才會行動
		g_L := 0.5 

		for {
			// ==========================================
			// 1. 光速從無鎖公佈欄讀取最新狀態
			// ==========================================
			rawPumpBid := state.PumpBid.Load()
			rawPumpAsk := state.PumpAsk.Load()
			rawUsdcPool := state.UsdcPool.Load()
			rawPumpPool := state.PumpPool.Load()

			// 確保所有數據都已經成功連線並寫入 (排除剛開機為 0 的狀況)
			if rawPumpBid == nil || rawPumpAsk == nil || rawUsdcPool == nil || rawPumpPool == nil {
				time.Sleep(10 * time.Millisecond)
				continue
			}

			pumpBid := rawPumpBid.(float64)
			pumpAsk := rawPumpAsk.(float64)
			usdcPool := rawUsdcPool.(float64)
			pumpPool := rawPumpPool.(float64)

			// 防呆：避免出現除以零的錯誤
			if pumpBid <= 0 || pumpAsk <= 0 || usdcPool <= 0 || pumpPool <= 0 {
				time.Sleep(10 * time.Millisecond)
				continue
			}

			// ==========================================
			// 2. 只要盤口或金庫任一邊有跳動，瞬間觸發微積分計算
			// ==========================================
			if pumpBid != lastPumpBid || pumpAsk != lastPumpAsk || usdcPool != lastUsdcPool || pumpPool != lastPumpPool {
				
				// 📈 策略 A：DEX 便宜 ➡️ 在 DEX 買 PUMP，在 CEX 賣 PUMP
				// --------------------------------------------------
				// 代幣 A = USDC (我們付出的), 代幣 B = PUMP (我們得到的)
				yA_1 := usdcPool
				yB_1 := pumpPool
				pA_1 := 1.0       // USDC 單位價值
				pB_1 := pumpBid   // 在 CEX 賣出 PUMP 的即時價格

				// 套利機會乘數 O
				O_1 := (yB_1 * pB_1) / (yA_1 * pA_1 * (1 + fee))

				if O_1 > 1.0 {
					// 最優下單數量 D_A (需要投入的 USDC)
					optDepositUsdc := (math.Sqrt(O_1) - 1) * yA_1
					
					// 流動性深度 L_B (換算為 USD 價值)
					L_B := yB_1 * pB_1
					
					// 最大毛利潤 (Gross Profit) => 也是極限小費天花板 (g_H)
					g_H := L_B * math.Pow(1-1/math.Sqrt(O_1), 2)

					if g_H > g_L {
						// 【博弈論策略區】決定實際要付出的 Jito Tip
						myGasFee := math.Max(g_L, g_H*0.20) // 出價 20% 利潤，且不低於底線
						netProfit := g_H - myGasFee

						fmt.Printf("[套利發現 🚀] 買入 DEX PUMP 現貨！\n")
						fmt.Printf("   📌 CEX 賣價: %.6f | DEX 均價約: %.6f\n", pumpBid, usdcPool/pumpPool)
						fmt.Printf("   💰 最優下單: 投入 %.2f USDC\n", optDepositUsdc)
						fmt.Printf("   ⛔ 絕對死線: 極限小費 g_H = %.2f U\n", g_H)
						fmt.Printf("   🎲 賽局出價: 決定支付小費 = %.2f U\n", myGasFee)
						fmt.Printf("   🎯 預期淨利: %.2f USDT 落袋\n", netProfit)
						fmt.Println("--------------------------------------------------")
					}
				}

				// 📉 策略 B：CEX 便宜 ➡️ 在 CEX 買 PUMP，在 DEX 賣 PUMP
				// --------------------------------------------------
				// 代幣 A = PUMP (我們付出的), 代幣 B = USDC (我們得到的)
				yA_2 := pumpPool
				yB_2 := usdcPool
				pA_2 := pumpAsk   // 在 CEX 買入 PUMP 的成本
				pB_2 := 1.0       // 換得 USDC 的單位價值

				O_2 := (yB_2 * pB_2) / (yA_2 * pA_2 * (1 + fee))

				if O_2 > 1.0 {
					optDepositPump := (math.Sqrt(O_2) - 1) * yA_2
					L_B := yB_2 * pB_2
					g_H := L_B * math.Pow(1-1/math.Sqrt(O_2), 2)

					if g_H > g_L {
						myGasFee := math.Max(g_L, g_H*0.20)
						netProfit := g_H - myGasFee

						fmt.Printf("[套利發現 💥] 賣出 DEX PUMP 現貨！\n")
						fmt.Printf("   📌 CEX 買價: %.6f | DEX 均價約: %.6f\n", pumpAsk, usdcPool/pumpPool)
						fmt.Printf("   💰 最優下單: 投入 %.2f 顆 PUMP\n", optDepositPump)
						fmt.Printf("   ⛔ 絕對死線: 極限小費 g_H = %.2f U\n", g_H)
						fmt.Printf("   🎲 賽局出價: 決定支付小費 = %.2f U\n", myGasFee)
						fmt.Printf("   🎯 預期淨利: %.2f USDT 落袋\n", netProfit)
						fmt.Println("--------------------------------------------------")
					}
				}

				// 更新本地狀態
				lastPumpBid, lastPumpAsk = pumpBid, pumpAsk
				lastUsdcPool, lastPumpPool = usdcPool, pumpPool
			}
			
			// 避免 for 迴圈瘋狂空轉榨乾 CPU
			time.Sleep(2 * time.Millisecond)
		}
	}()
}