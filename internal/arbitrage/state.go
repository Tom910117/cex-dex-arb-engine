package arbitrage

import "sync/atomic"

// MarketState 整個系統唯一共用的「無鎖公佈欄」
type marketState struct {
	// 每個變數後面加上 [64]byte 的 Padding (快取線填充)
	// '_' 代表匿名變數，告訴編譯器「這只是用來佔空間的，不要管它」
	// 這樣可以保證每個 atomic.Uint64 都獨佔一條 L1 Cache Line，徹底消滅偽共享 (False Sharing)

	pumpBid atomic.Uint64 
	_      [64]byte     // 隔開 EthBid 與 EthAsk

	pumpAsk atomic.Uint64 
	_      [64]byte     // 隔開 EthAsk 與 SolBid

	solBid atomic.Uint64 
	_      [64]byte     // 隔開 SolBid 與 SolAsk

	solAsk atomic.Uint64 
	_      [64]byte     // 
	
	// ==========================================
	// 新增：Solana DEX 流動性池庫存
	// ==========================================
	usdcPool atomic.Uint64 
	_        [64]byte     // 隔開 UsdcPool 與 PumpPool

	pumpPool atomic.Uint64 
	_       [64]byte      // 尾部防護
}

// NewMarketState 建立並初始化公佈欄
func newMarketState() *marketState {
	m := &marketState{}
	
	m.pumpBid.Store(0)
	m.pumpAsk.Store(0)
	m.solBid.Store(0)
	m.solAsk.Store(0)
	m.usdcPool.Store(0)
	m.pumpPool.Store(0)
	
	return m
}