package arbitrage

import (
	"log"
	"math"
)

// OPrimeCache 儲存特定套利空間 (O') 下的所有預算陣列
type oPrimeCache struct {
	ZHat   float64
	ZArray []float64
	XArray []float64
	IArray []float64
}

// GameTheoryTables 全域唯讀查表庫(長度 250，足以涵蓋 0 到 249 bps)
type gameTheoryTables struct {
	// Key: (O_prime - 1.0) * 10000。例如 O_prime = 1.0015, Key = 15
	Caches [250]*oPrimeCache
}

// 數學函式區 (對應論文公式)
//不使用Pow 減少計算時間
func qHat(x, oPrime float64) float64 {
	temp := 1 + x
	return (1.0 / (temp * temp)) - (1.0 / oPrime)
}

func dQdx(x float64) float64 {
	temp := 1 + x
	return -2.0 / (temp * temp * temp)
}

func vFunc(x float64) float64 {
	return ((1 + x) * (1 + 2*x)) / (2 * (x * x))
}

func kFunc(x, xBar float64) float64 {
	num1 := 2 * (1 + x) * (1 + xBar) * (1 + 2*xBar)
	num2 := xBar * (1 + xBar) * (1 + 2*xBar)
    
	temp1 := 1 + x
	temp2 := 1 + xBar + x
	den := 2 * xBar * (temp1 * temp1) * (temp2 * temp2)
	return (num1 + num2) / den
}

// partialKx 透過微小變量進行數值微分，避免手刻複雜偏微分公式出錯
func partialKx(x, xBar float64) float64 {
	h := 1e-8
	return (kFunc(x+h, xBar) - kFunc(x-h, xBar)) / (2 * h)
}

// BuildPrecomputedTables 系統啟動時的初始化引擎 (階段一)
func buildPrecomputedTables() *gameTheoryTables {
	log.Println("[Engine] 開始建立賽局理論 CDF 查表快取...")
	// 初始化固定長度陣列
	tables := &gameTheoryTables{}

	// 遍歷實戰中可能出現的套利空間，例如 O' 從 1.0010 到 1.0200 (10 到 200 bps)

	for opBps := 10; opBps <= 200; opBps++ {
		oPrime := 1.0 + (float64(opBps) / 10000.0)
		
		// 1. 提早計算起點 X0
		currentX := math.Sqrt(oPrime) - 1.0

		// 2. 動態計算專屬步長 dZ (目標：強迫切出約 5000 步)
		dZ := 0.0002 / vFunc(currentX)

		cache := &oPrimeCache{
			ZArray: make([]float64, 0, 10000),
			XArray: make([]float64, 0, 10000),
			IArray: make([]float64, 0, 10000),
		}

		// Index 0 初始化
		currentZ := 0.0
		currentI := 0.0

		cache.ZArray = append(cache.ZArray, currentZ)
		cache.XArray = append(cache.XArray, currentX)
		cache.IArray = append(cache.IArray, currentI)

		n := 0
		for {
			// 1. 計算公式 37 分母的歷史黎曼和 (積分)
			//這裡使用梯形法增加精準度
			integral := 0.0
			for j := 0; j < n; j++ {
				val1 := partialKx(cache.XArray[n], cache.XArray[j])
				val2 := partialKx(cache.XArray[n], cache.XArray[j+1])
				integral += (val1 + val2) * dZ / 2.0
			}

			// 2. 計算當下的斜率 Slope_n
			slopeN := -kFunc(cache.XArray[n], cache.XArray[n]) / (integral - dQdx(cache.XArray[n]))

			// 3. 前向歐拉法推進至 n+1 狀態
			nextZ := cache.ZArray[n] + dZ
			nextX := cache.XArray[n] + (slopeN * dZ)
			
			// 額外防呆：如果 nextX 已經跌無可跌，代表極限已到，強制結束避免無限迴圈
			if nextX <= 1e-9 {
				cache.ZHat = nextZ
				break
			}

			//計算機率 I (改用梯形法，徹底壓制誤差累積)
			nextI := cache.IArray[n] + ((vFunc(cache.XArray[n]) + vFunc(nextX)) * dZ / 2.0)

			// 4. 寫入快取
			cache.ZArray = append(cache.ZArray, nextZ)
			cache.XArray = append(cache.XArray, nextX)
			cache.IArray = append(cache.IArray, nextI)

			// 5. 終止條件：機率 I 達到 1.0 (公式 27)
			if nextI >= 1.0 {
				cache.ZHat = nextZ
				break
			}
			n++
		}
		tables.Caches[opBps] = cache
	}
	
	log.Println("[Engine] CDF 查表快取建立完成！")
	return tables
}