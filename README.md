# CEX-DEX Microsecond Arbitrage Engine (Solana / Binance)

這是一個基於 Go 語言開發的機構級低延遲 CEX-DEX 套利系統。本引擎利用預先計算的賽局理論 (Game-Theoretic) 納許均衡模型與無鎖共享記憶體 (Lock-Free Shared Memory) 架構，精準捕捉 Solana AMM 資金池 (如 Raydium) 與 Binance 訂單簿之間的瞬時定價失效。

---

## 核心架構概覽 (Architecture Overview)

系統嚴格將「市場數據感知層」、「量化微積分引擎」與「執行層」解耦，藉此最小化快取線顛簸 (Cache-Line Thrashing) 並完全消除排程延遲。

### 1. 數據感知層 (Ingestion Layer)
* **Binance 聚合報價流**: 透過長連線 WebSocket 實時維護 CEX 最佳買賣價。
* **Solana 金庫監聽器**: 透過 Helius WebSocket (`accountSubscribe`) 低延遲追蹤 Raydium AMM 狀態。架構已預留 Yellowstone Geyser gRPC 直連升級路徑。
* **Tick 合併處理 (Tick Conflation)**: 自動過濾次毫秒級別的重複狀態更新，避免運算資源浪費。

### 2. 低延遲狀態與併發模型 (Zero-Lock Concurrency)
* **無鎖公佈欄 (Lock-Free Shared State)**: 捨棄傳統 `Mutex` 鎖與 `Channel`，採用 `sync/atomic` 指標維護全域報價狀態，確保熱路徑 (Hot Path) 讀取延遲小於 10 奈秒。
* **冷熱路徑分離 (Cold/Hot Path Separation)**: 數學運算與查表邏輯在熱路徑中無干擾全速空轉；系統優雅關機 (Graceful Shutdown) 檢查則透過硬體原子操作隔離於閒置的冷路徑中，實現效能零損耗。

### 3. 微積分大腦與納許均衡決策 (Calculus & Nash Equilibrium)
* **無因次預算神表 (Precomputed Dimensionless Cache)**: 解決連續微分方程式在實時運算中的效能瓶頸，將複雜積分預先壓縮為 $O(1)$ 複雜度的陣列查表 (覆蓋 1 至 200 Bps 套利空間)。
* **自適應網格壓縮 (Adaptive Grid Optimization)**: 動態調整微積分步長 ($dZ$)，在保持 $10^{-10}$ 精度的前提下，將初始化時間由數小時大幅壓縮至約 7 秒。
* **賽局最佳化下單**: 直接針對鏈上掠奪性 MEV 機器人計算最佳 Gas 賄賂小費 (Tip) 與下單比例，確保在內捲競局中維持正向期望值 (Positive EV)。

---

## 效能指標 (Performance Metrics)

| 測量項目 | 延遲 / 耗時 | 實作細節 |
| :--- | :--- | :--- |
| **狀態讀取延遲** | `< 10 ns` | `sync/atomic` 記憶體直接載入，無 Heap 分配 |
| **決策查表時間** | `< 100 ns` | 於預算納許均衡陣列中執行二元搜尋 |
| **引擎煞車延遲** | `< 1 ms` | 非阻塞 (Non-blocking) 原子訊號中斷機制 |
| **積分表初始化** | `~7.1 s` | 動態自適應 $dZ$ 步長微積分預算 |

---

## 市場微觀結構與理論修正 (Market Microstructure Enhancements)

現有學術界關於 CEX-DEX 套利的文獻，多半假設 CEX 具備「無限深度的流動性」，這在長尾山寨幣 (如 PUMP) 實戰中是致命盲點。本引擎針對真實市場摩擦進行了實戰修正：
* **CEX 滑價動態模型 (VWAP)**: 引擎並非單純採用 BBA (Best Bid/Ask)，而是設計為可根據 Binance 訂單簿深度流 (Depth Stream) 動態調整套利空間 $O'$。
* **不對稱資金配置 (Asymmetric Capital Allocation)**: 支援在 DEX 端部署現貨本金，同時在 CEX 端透過合約 (Perpetual Futures) 槓桿對沖，最大化資金周轉率並確保部位的市場中性 (Market Neutral)。

---

## 開發路線圖 (Roadmap)

- [x] 具備原子同步機制的無鎖市場狀態公佈欄
- [x] 搭載自適應步長壓縮的納許均衡預算神表
- [x] 基於原子控制訊號的冷熱路徑優雅關機機制
- [ ] 整合 Jito Block Engine 實作 gRPC Bundle 交易提交
- [ ] 接入 Yellowstone Geyser gRPC 實現記憶體至串流的極致報價擷取

---

## 參考文獻與致謝 (References & Acknowledgements)

本引擎中用於 MEV 賄賂的賽局理論框架與納許均衡推導，主要啟發自以下學術研究：
* **《Arbitrage on Decentralized Exchanges》** by Xue Dong He, 2025. 

**實作註記 (Implementation Note)：** 儘管原論文提供了一個嚴謹的連續時間數學模型，但其推導前提是假設 CEX 具備「無限深度的流動性」。為了將該學術理論部署至極度受限且對延遲極度敏感的真實高頻交易生產環境中，本 Go 專案引入了多項實用的工程改良（包含自適應網格 $dZ$ 步長優化、VWAP 滑價模型，以及無鎖記憶體存取架構）。


# CEX-DEX Microsecond Arbitrage Engine (Solana / Binance)

An institutional-grade, low-latency CEX-DEX arbitrage system engineered in Go. The engine exploits transient pricing inefficiencies between Solana AMM pools (Raydium) and Binance order books using precomputed Game-Theoretic Nash Equilibrium models and lock-free shared memory primitives.

---

## Architecture Overview

The system strictly decouples the Market Data Ingestion layer, Quantitative Computation Engine, and Execution Layer to minimize cache-line thrashing and eliminate scheduling latency.

### 1. Ingestion Layer (Feed Handlers)
* **Binance Aggregate Trade Streams**: Real-time order book ticker via managed WebSocket.
* **Solana Vault Listener**: Low-latency Raydium AMM vault tracking via Helius WebSocket (`accountSubscribe`), with planned migration path to Yellowstone Geyser gRPC.
* **Tick Conflation Handling**: Suppresses duplicate calculations on identical state changes at sub-millisecond intervals.

### 2. Low-Latency State & Concurrency Model (Zero-Lock)
* **Lock-Free Shared State**: Uses `sync/atomic` pointers to maintain the global order-book bulletin board, bypassing mutex locks and channel synchronization overhead on hot read paths (<10ns access time).
* **Cold/Hot Path Separation**: Mathematical calculus and table lookups run uninhibited in hot execution loops; graceful shutdown checks are localized to cold idle branches using hardware atomic primitives.

### 3. Calculus Engine & Nash Equilibrium Lookups
* **Precomputed Dimensionless Cache**: Compresses the Continuous Differential Equation (CDF) space into an $O(1)$ flat array of 190 bins (1 to 200 bps spreads).
* **Adaptive Grid Optimization**: Dynamically adjusts calculus integration step sizes ($dZ$) to reduce initialization time from hours to ~7 seconds, maintaining $10^{-10}$ precision.
* **Optimal Game-Theoretic Bidding**: Derives analytical gas fees and trade size parameters directly against predatory MEV searchers to guarantee positive expected value.

---

## Key Performance Metrics

| Metric | Measured Value | Implementation Detail |
| :--- | :--- | :--- |
| **State Read Latency** | `< 10 ns` | `sync/atomic` memory loads without heap allocations |
| **Decision Lookup Time** | `< 100 ns` | Binary search over precomputed Nash equilibrium arrays |
| **Engine Shutdown Latency** | `< 1 ms` | Non-blocking atomic control signal |
| **Table Initialization** | `~7.1 s` | Dynamic adaptive step size $dZ$ calculus precomputation |

---

## Market Microstructure & Theoretical Enhancements

Existing academic literature on CEX-DEX arbitrage often assumes infinite CEX liquidity. This engine addresses critical real-world friction:
* **CEX Slippage Model (VWAP)**: Adjusts the arbitrage threshold $O'$ dynamically by mapping capital requirements against Binance depth streams.
* **Asymmetric Capital Allocation**: Structures spot DEX inventory alongside leveraged perpetual futures on CEX to maximize capital turnover while preserving market neutrality.

---

## Roadmap

- [x] Zero-lock market state bulletin board with atomic synchronization
- [x] Precomputed Nash equilibrium cache with adaptive step sizing
- [x] Graceful shutdown mechanisms with atomic control signals
- [ ] Integration with Jito Block Engine via gRPC bundle submissions
- [ ] Yellowstone Geyser gRPC plugin integration for direct memory-to-stream ingestion

---

## References & Acknowledgements

The theoretical game-theoretic framework and Nash Equilibrium derivation for MEV bribery used in this engine are inspired by the academic research in:
* **"Arbitrage on Decentralized Exchanges"** by Xue Dong He, 2025.

**Implementation Note:** While the original paper provides a robust continuous-time mathematical model assuming infinite CEX liquidity, this Go implementation introduces practical engineering adaptations (Adaptive Grid $dZ$, VWAP slippage modeling, and Lock-Free memory access) to deploy the theory into a highly constrained, latency-sensitive production environment.