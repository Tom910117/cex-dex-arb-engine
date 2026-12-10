package arbitrage

const (
	// RingBuffer 容量必須是 2 的次方
	orderBufferSize = 1024 
	orderBufferMask = orderBufferSize - 1
)

// arbOrder 是裝載於 RingBuffer 上的開單指令
type arbOrder struct {
	direction   string  // "DEX_TO_CEX" 或 "CEX_TO_DEX"
	amountIn    float64 // 投入資金 (USDC 或 PUMP)
	expectedNet float64 // 預期淨利 (用來做最後發單前的安全防呆)
}

// 全域連續陣列，作為 Disruptor 的底層實體記憶體
var orderRingBuffer = [orderBufferSize]arbOrder{}