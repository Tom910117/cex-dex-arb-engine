package types

import "sync/atomic"

// MarketState 整個系統唯一共用的「無鎖公佈欄」
type MarketState struct {
	// 每個變數後面加上 [64]byte 的 Padding (快取線填充)
	// '_' 代表匿名變數，告訴編譯器「這只是用來佔空間的，不要管它」
	// 這樣可以保證每個 atomic.Value 都獨佔一條 L1 Cache Line，徹底消滅偽共享 (False Sharing)

	PumpBid atomic.Value 
	_      [64]byte     // 隔開 EthBid 與 EthAsk

	PumpAsk atomic.Value 
	_      [64]byte     // 隔開 EthAsk 與 SolBid

	SolBid atomic.Value 
	_      [64]byte     // 隔開 SolBid 與 SolAsk

	SolAsk atomic.Value 
	_      [64]byte     // 
	
	// ==========================================
	// 新增：Solana DEX 流動性池庫存
	// ==========================================
	UsdcPool atomic.Value 
	_        [64]byte     // 隔開 UsdcPool 與 PumpPool

	PumpPool atomic.Value 
	_       [64]byte      // 尾部防護
}

// NewMarketState 建立並初始化公佈欄
func NewMarketState() *MarketState {
	m := &MarketState{}
	
	m.PumpBid.Store(0.0)
	m.PumpAsk.Store(0.0)
	m.SolBid.Store(0.0)
	m.SolAsk.Store(0.0)
	m.UsdcPool.Store(0.0)
	m.PumpPool.Store(0.0)
	
	return m
}