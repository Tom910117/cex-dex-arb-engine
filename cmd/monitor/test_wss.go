package main

import (
	"log"
	"time"

	"cex-dex-shadow/internal/engine"
)

func main() {
	log.Println("[Test] 開始執行預運算引擎測試...")
	
	// 記錄運算耗時
	startTime := time.Now()
	
	// 執行階段一：建構神表
	godTables := engine.BuildPrecomputedTables()
	
	elapsed := time.Since(startTime)
	log.Printf("[Test] CDF 查表快取建立完成！總耗時: %s\n", elapsed)

	// 測試撈取 O' = 1.0200 (對應 BPS Key = 20) 的快取資料
	testKey := 10
	cache := godTables.Caches[testKey]
	if cache == nil {
		log.Fatalf("[Error] 找不到 O' 變數 Key: %d 的快取", testKey)
	}

	arrLen := len(cache.ZArray)
	log.Println("==================================================")
	log.Printf("套利空間 O' = 1.0010 (Key: %d) 預算結果\n", testKey)
	log.Printf("-> 總步數 (陣列長度): %d\n", arrLen)
	log.Printf("-> 賽局極限常數 (Z_Hat): %.8f\n", cache.ZHat)
	log.Println("==================================================")

	// 🚨 動態判定：如果陣列小於 5，就只印出實際長度
	printCount := 5
	if arrLen < printCount {
		printCount = arrLen
	}

	// 印出前幾筆資料
	log.Println("[起點推導軌跡]")
	for i := 0; i < printCount; i++ {
		log.Printf("Index %d | Z: %.8f | X: %.8f | I(機率): %.8f\n", 
			i, cache.ZArray[i], cache.XArray[i], cache.IArray[i])
	}

	log.Println("...")

	// 🚨 動態判定最後幾筆的起點，防止 index 變成負數
	startIdx := arrLen - 5
	if startIdx < 0 {
		startIdx = 0
	}
	
	// 印出最後幾筆資料
	log.Println("[終點收斂軌跡]")
	for i := startIdx; i < arrLen; i++ {
		log.Printf("Index %d | Z: %.8f | X: %.8f | I(機率): %.8f\n", 
			i, cache.ZArray[i], cache.XArray[i], cache.IArray[i])
	}
}