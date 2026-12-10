package arbitrage

import (
	"fmt"
	"log"
	"math"
	"math/rand/v2" // Go 1.22 的無鎖極速亂數引擎
	"sort"
	"sync/atomic"
	"time"

	"github.com/smarty/go-disruptor"
)

// StartCalculator 接收公佈欄與神表，啟動高頻套利大腦
func startCalculator(stopFlag *atomic.Bool, state *marketState, godTables *gameTheoryTables, dispatcher disruptor.Disruptor) {
	log.Println("[Engine] 大腦層計算引擎已啟動，加載賽局 CDF 神表與無鎖公佈欄...")

	go func() {
		// 協程私有變數：紀錄上一次計算的狀態，避免對相同的報價重複運算 (純粹的 Thread-Local，無鎖)
		var lastPumpBid, lastPumpAsk float64
		var lastUsdcPool, lastPumpPool float64

		// 摩擦係數常數化
		f := 0.0025     // DEX 手續費 (0.25%)
		delta := 0.0005 // CEX 手續費 (0.05%)

		// 當前網路底薪 (實戰中應從 RPC 取得，這裡模擬為 0.5 USDC)
		g_L := 0.5

		for {
			//煞車機制：每次迴圈開頭先看一眼老闆是否下達關機指令 (耗時 < 1ns)
			if stopFlag.Load() {
				log.Println("[Engine] 收到關機訊號，計算大腦安全退出。")
				return
			}

			// ==========================================
			// 1. 光速原子讀取 (耗時 < 10ns)
			// ==========================================
			rawPumpBid := state.pumpBid.Load()
			rawPumpAsk := state.pumpAsk.Load()
			rawUsdcPool := state.usdcPool.Load()
			rawPumpPool := state.pumpPool.Load()

			if rawPumpBid == 0 || rawPumpAsk == 0 || rawUsdcPool == 0 || rawPumpPool == 0 {
				time.Sleep(1 * time.Millisecond)
				continue
			}

			pumpBid := math.Float64frombits(rawPumpBid)
			pumpAsk := math.Float64frombits(rawPumpAsk)
			usdcPool := math.Float64frombits(rawUsdcPool)
			pumpPool := math.Float64frombits(rawPumpPool)

			if pumpBid <= 0 || pumpAsk <= 0 || usdcPool <= 0 || pumpPool <= 0 {
				time.Sleep(1 * time.Millisecond)
				continue
			}

			// ==========================================
			// 2. 狀態跳動檢測 (Tick Conflation 處理)
			// ==========================================
			if pumpBid != lastPumpBid || pumpAsk != lastPumpAsk || usdcPool != lastUsdcPool || pumpPool != lastPumpPool {

				// 📈 策略 A：DEX 便宜 ➡️ 在 DEX 買入 PUMP，在 CEX 賣出 PUMP
				yA := usdcPool
				yB := pumpPool
				pA := 1.0     // USDC 價值
				pB := pumpBid // CEX 賣出價格

				// 1-1. 計算有效流動性 L'_B
				L_B_prime := yB * pB * (1 - delta)

				// 1-2. 計算有效套利空間 O'
				oPrime := (yB * pB * (1 - delta)) / (yA * pA * (1 + f) * (1 + delta))

				if oPrime > 1.0010 { // 大於 10 bps 才啟動引擎 (過濾微小雜訊)

					// 1-3. 邊界防呆與 Key 映射
					opBps := int(math.Round((oPrime - 1.0) * 10000.0))
					if opBps > 200 {
						opBps = 200 // 防呆：極端暴利鎖定在最高 200 BPS 表格
					}

					cache := godTables.Caches[opBps]
					if cache != nil {
						// 1-4. 計算極限毛利天花板 (直接展開 x*x 提升效能)
						temp := 1.0 - (1.0 / math.Sqrt(oPrime))
						g_H_max := L_B_prime * (temp * temp)

						var alphaStar float64
						var g_H float64

						// ==========================================
						// 階段 2：賽局閥值判定與出手機率鎖定
						// ==========================================
						if (g_H_max - g_L) >= (L_B_prime * cache.ZHat) {
							// Case (i): 利潤豐厚局
							alphaStar = 1.0
							g_H = g_L + (L_B_prime * cache.ZHat)
						} else {
							// Case (ii): 極限內捲局
							g_H = g_H_max
							zMax := (g_H_max - g_L) / L_B_prime

							// 二元搜尋找 zMax，鎖定 alphaStar
							idxMax := sort.SearchFloat64s(cache.ZArray, zMax)
							if idxMax >= len(cache.IArray) {
								idxMax = len(cache.IArray) - 1
							}
							alphaStar = cache.IArray[idxMax]
						}

						// ==========================================
						// 階段 3：擲骰定生死與還原
						// ==========================================
						R := rand.Float64() // 1~2 奈秒極速無鎖亂數

						if R > alphaStar {
							log.Printf("[撤退] O' = %.4f | 出手機率 %.2f%% | 骰出 %.4f -> 放棄內捲\n", oPrime, alphaStar*100, R)
						} else {
							// 果斷出擊：二元搜尋找 R 在 IArray 的位置
							idxTarget := sort.SearchFloat64s(cache.IArray, R)
							if idxTarget >= len(cache.ZArray) {
								idxTarget = len(cache.ZArray) - 1
							}

							zTarget := cache.ZArray[idxTarget]
							xTarget := cache.XArray[idxTarget]

							// 還原物理參數
							myGasFee := g_H - (L_B_prime * zTarget)
							amountInUsdc := yA * xTarget
							netProfit := g_H_max - myGasFee

							// ==========================================
							// 階段 4：大腦生產者寫入 RingBuffer 並觸發雙邊工人
							// ==========================================
							// 4-1. 向 Disruptor 申請一個空位序號
							sequence := dispatcher.Reserve(1)

							// 4-2. 將定型資料複製寫入連續陣列
							orderRingBuffer[sequence&orderBufferMask] = arbOrder{
								direction:   "DEX_TO_CEX",
								amountIn:    amountInUsdc,
								expectedNet: netProfit,
							}

							// 4-3. 啟動記憶體屏障，喚醒消費者同時發出 API！
							dispatcher.Commit(sequence, sequence)

							fmt.Printf("[套利出擊 🚀] 買入 DEX，賣出 CEX (O' = %.4f)\n", oPrime)
							fmt.Printf("   📈 出手機率: %.2f%% | 骰子結果: %.4f (勝)\n", alphaStar*100, R)
							fmt.Printf("   💰 下單投入: %.2f USDC\n", amountInUsdc)
							fmt.Printf("   ⛔ 天花板:   %.2f U\n", g_H)
							fmt.Printf("   🎲 賽局小費: %.2f U (Z=%.8f)\n", myGasFee, zTarget)
							fmt.Printf("   🎯 預期淨利: %.2f U\n", netProfit)
							fmt.Println("--------------------------------------------------")
						}
					}
				}

				// 📉 策略 B：CEX 便宜 ➡️ 在 CEX 買入 PUMP，在 DEX 賣出 PUMP
				yA_B := pumpPool
				yB_B := usdcPool
				pA_B := pumpAsk // CEX 買價 (Ask)
				pB_B := 1.0     // USDC 價值

				// 1-1. 計算有效流動性 L'_B
				LB_prime_B := yB_B * pB_B * (1 - delta)

				// 1-2. 計算有效套利空間 O'
				oPrime_B := (yB_B * pB_B * (1 - delta)) / (yA_B * pA_B * (1 + f) * (1 + delta))

				if oPrime_B > 1.0010 {

					opBps_B := int(math.Round((oPrime_B - 1.0) * 10000.0))
					if opBps_B > 200 {
						opBps_B = 200
					}

					cache_B := godTables.Caches[opBps_B] // O(1) 陣列直取
					if cache_B != nil {
						temp_B := 1.0 - (1.0 / math.Sqrt(oPrime_B))
						g_H_max_B := LB_prime_B * (temp_B * temp_B)

						var alphaStar_B float64
						var g_H_B float64

						// 階段 2：賽局閥值判定
						if (g_H_max_B - g_L) >= (LB_prime_B * cache_B.ZHat) {
							alphaStar_B = 1.0
							g_H_B = g_L + (LB_prime_B * cache_B.ZHat)
						} else {
							g_H_B = g_H_max_B
							zMax_B := (g_H_max_B - g_L) / LB_prime_B

							idxMax_B := sort.SearchFloat64s(cache_B.ZArray, zMax_B)
							if idxMax_B >= len(cache_B.IArray) {
								idxMax_B = len(cache_B.IArray) - 1
							}
							alphaStar_B = cache_B.IArray[idxMax_B]
						}

						// 階段 3：擲骰與還原
						R_B := rand.Float64()

						if R_B > alphaStar_B {
							log.Printf("[撤退] O' = %.4f | 骰出 %.4f > 出手機率 %.2f%%\n", oPrime_B, R_B, alphaStar_B*100)
						} else {
							idxTarget_B := sort.SearchFloat64s(cache_B.IArray, R_B)
							if idxTarget_B >= len(cache_B.ZArray) {
								idxTarget_B = len(cache_B.ZArray) - 1
							}

							zTarget_B := cache_B.ZArray[idxTarget_B]
							xTarget_B := cache_B.XArray[idxTarget_B]

							myGasFee_B := g_H_B - (LB_prime_B * zTarget_B)
							amountInPump := yA_B * xTarget_B // 實際投入 DEX 的 PUMP 數量
							netProfit_B := g_H_max_B - myGasFee_B

							// ==========================================
							// 階段 4：大腦寫入 RingBuffer
							// ==========================================
							sequence := dispatcher.Reserve(1)

							orderRingBuffer[sequence&orderBufferMask] = arbOrder{
								direction:   "CEX_TO_DEX",
								amountIn:    amountInPump,
								expectedNet: netProfit_B,
							}

							dispatcher.Commit(sequence, sequence)

							fmt.Printf("[套利出擊 💥] 在 CEX 買，往 DEX 倒貨 (O' = %.4f)\n", oPrime_B)
							fmt.Printf("   📈 出手機率: %.2f%% | 骰子結果: %.4f (勝)\n", alphaStar_B*100, R_B)
							fmt.Printf("   💰 下單投入: %.2f PUMP\n", amountInPump)
							fmt.Printf("   ⛔ 天花板:   %.2f U\n", g_H_B)
							fmt.Printf("   🎲 賽局小費: %.2f U\n", myGasFee_B)
							fmt.Printf("   🎯 預期淨利: %.2f U\n", netProfit_B)
							fmt.Println("--------------------------------------------------")
						}
					}
				}

				// 更新本地紀錄
				lastPumpBid, lastPumpAsk = pumpBid, pumpAsk
				lastUsdcPool, lastPumpPool = usdcPool, pumpPool
			}

			// 防空轉，根據硬體效能微調。若要壓榨極限，可改為 runtime.Gosched()
			time.Sleep(1 * time.Millisecond)
		}
	}()
}
