package arbitrage

import (
	"log"
)

// cexExecutor 負責向 Binance 發送真實訂單
type cexExecutor struct {
	// 未來這裡會放 apiKey 與 apiSecret
}

// Handle 實作 disruptor 的消費者介面
func (c cexExecutor) Handle(lower, upper int64) {
	for ; lower <= upper; lower++ {
		order := orderRingBuffer[lower&orderBufferMask]
		log.Printf("[CEX 工人] 收到指令 ⚡ 方向: %s | 投入量: %.4f | 預期淨利: %.4f",
			order.direction, order.amountIn, order.expectedNet)
		// 未來實作：呼叫 Binance API 下單
	}
}

// dexExecutor 負責向 Solana 發送 RPC 交易簽名
type dexExecutor struct {
	// 未來這裡會放 privateKey
}

func (d dexExecutor) Handle(lower, upper int64) {
	for ; lower <= upper; lower++ {
		order := orderRingBuffer[lower&orderBufferMask]
		log.Printf("[DEX 工人] 收到指令 ⚡ 方向: %s | 投入量: %.4f | 預期淨利: %.4f",
			order.direction, order.amountIn, order.expectedNet)
		// 未來實作：建構 Solana 交易並發送 RPC
	}
}
