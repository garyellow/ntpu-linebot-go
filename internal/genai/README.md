# genai

封裝 LLM API 功能，提供 NLU 意圖解析和查詢擴展，支援多提供者自動故障轉移。

## 功能

- **IntentParser**: NLU 意圖解析器（Function Calling 實作）
- **QueryExpander**: 查詢擴展器（同義詞、縮寫、翻譯）
- **Multi-Provider Fallback**: 自動故障轉移和重試機制
- **Unified LLM Chain**: IntentParser 與 QueryExpander 共用 provider/model 切換邏輯；每次模型呼叫有 timeout，優先切換替代模型，沒有替代模型時才 retry

## 支援的 LLM 提供者

| 提供者 | IntentParser 預設模型鏈 | QueryExpander 預設模型鏈 | 備註 |
|--------|------------------------|----------------------------|------|
| **Gemini** | gemini-3.5-flash-lite, gemini-3.1-flash-lite, gemma-4-31b-it, gemma-4-26b-a4b-it | gemini-3.5-flash-lite, gemini-3.1-flash-lite, gemma-4-31b-it, gemma-4-26b-a4b-it | Google AI Studio |
| **Groq** | qwen/qwen3.8-27b, openai/gpt-oss-120b, openai/gpt-oss-20b | qwen/qwen3.8-27b, openai/gpt-oss-120b, openai/gpt-oss-20b | OpenAI-compatible |
| **Cerebras** | qwen-3.8-27b, gpt-oss-120b | qwen-3.8-27b, gpt-oss-120b | OpenAI-compatible |
| **OpenAI-Compatible** | (自訂) | (自訂) | 支援 Ollama, LM Studio, vLLM 等 |

## 檔案結構

```
internal/genai/
├── types.go              # 共享類型定義 (IntentParser, QueryExpander interfaces)
├── errors.go             # 錯誤分類和重試判斷
├── retry.go              # AWS Full Jitter 重試輔助
├── chain.go              # 共用 LLM provider/model chain runner
├── gemini_intent.go      # Gemini IntentParser 實作
├── gemini_expander.go    # Gemini QueryExpander 實作
├── openai_intent.go      # OpenAI-compatible IntentParser 實作 (Groq/Cerebras)
├── openai_expander.go    # OpenAI-compatible QueryExpander 實作 (Groq/Cerebras)
├── provider_fallback.go  # 跨提供者故障轉移
├── factory.go            # 工廠函式
├── functions.go          # Function Calling 函式定義
├── prompts.go            # 系統提示詞
└── README.md
```

## 故障轉移架構

```
使用者請求
    ↓
┌─────────────────────────────────────────────────┐
│  FallbackIntentParser / FallbackQueryExpander   │
├─────────────────────────────────────────────────┤
│  1. 共用 LLM chain runner                         │
│     - 單次 provider/model 呼叫 timeout: 5s        │
│     - 有替代模型時優先 fallback，不重試同模型       │
│     - 沒有替代模型時才用 Full Jitter retry         │
│     - 400/422 → 直接失敗；401/403/404 → fallback │
│                                                 │
│  2. 模型順位交錯                                  │
│     - 各 provider 第一順位模型先試，再進第二順位     │
│     - 記錄 metrics (ntpu_llm_fallback_total)    │
│                                                 │
│  3. 優雅降級 (QueryExpander only)                │
│     - 全部失敗 → 課程搜尋使用原始查詢繼續 BM25       │
└─────────────────────────────────────────────────┘
```

## NLU Intent Parser

使用 Gemini Function Calling (ANY mode) 和 OpenAI-compatible providers (required mode) 解析使用者自然語言意圖。
強制 function calling 確保穩定性，透過 `direct_reply` function 處理閒聊、澄清等非查詢情境。

## Intent Parser (意圖解析)

### 支援的意圖

| 函式名稱 | 模組 | 說明 |
|---------|------|------|
| `course_search` | course | 課程/教師名稱搜尋 |
| `course_extended` | course | 延伸課程搜尋 (更多學期) |
| `course_historical` | course | 歷史課程搜尋 (指定學年) |
| `course_smart` | course | 課程智慧搜尋 |
| `course_uid` | course | 課號查詢 |
| `id_search` | id | 學生姓名搜尋 |
| `id_student_id` | id | 學號查詢 |
| `id_year` | id | 學年查詢 (查詢該學年學生) |
| `id_department` | id | 科系搜尋 (查詢該系學生) |
| `id_dept_codes` | id | 科系代碼列表查詢 |
| `contact_search` | contact | 聯絡資訊搜尋 |
| `contact_emergency` | contact | 緊急電話 |
| `program_list` | program | 列出所有學程 |
| `program_search` | program | 搜尋學程 |
| `program_courses` | program | 查詢學程課程 |
| `help` | help | 使用說明 |
| `direct_reply` | direct_reply | 直接回覆（閒聊、澄清、離題詢問）|

### 使用方式

```go
import "ntpu-linebot/internal/genai"

// 透過工廠函數建立 (自動配置故障轉移)
llmConfig := genai.LLMConfig{
    Gemini: genai.ProviderConfig{APIKey: geminiKey},
    Groq: genai.ProviderConfig{APIKey: groqKey},
    Cerebras: genai.ProviderConfig{APIKey: cerebrasKey},
    OpenAI: genai.ProviderConfig{APIKey: openaiKey, Endpoint: "http://localhost:1234/v1/", IntentModels: []string{"gpt-4o-mini"}},
    Providers: []genai.Provider{genai.ProviderGemini, genai.ProviderGroq, genai.ProviderCerebras, genai.ProviderOpenAI},
}
parser, err := genai.CreateIntentParser(ctx, llmConfig)
if err != nil {
    return err
}
defer parser.Close()

// 解析使用者輸入
result, err := parser.Parse(ctx, "我想找微積分的課")
if err != nil {
    return err
}

// 結果包含模組、意圖、參數
// result.Module = "course"
// result.Intent = "search"
// result.Params["keyword"] = "微積分"
// result.FunctionName = "course_search"
```

## Query Expander (查詢擴展)

獨立的查詢擴展模組，用於增強 BM25 搜尋效果。

### 功能說明

當使用者輸入智慧搜尋查詢時，`QueryExpander` 會自動擴展查詢，添加：

1. **英文縮寫的全稱**: AWS → Amazon Web Services
2. **跨語言翻譯**: AI → 人工智慧, 程式設計 → programming
3. **相關概念和同義詞**: 雲端 → cloud computing, 雲端服務
4. **受控推論補充**: 在不偏離主題的前提下，補充少量對課綱檢索有幫助的高價值詞

### 使用範例

| 原始查詢 | 擴展後 |
|---------|--------|
| `AWS` | `AWS Amazon Web Services 雲端服務 雲端運算 cloud computing EC2 S3` |
| `我想學 AI` | `AI 人工智慧 artificial intelligence 機器學習 machine learning 深度學習` |
| `程式設計` | `程式設計 programming 軟體開發 coding 程式語言 software development` |
| `資料分析` | `資料分析 data analysis 數據分析 統計 statistics 資料科學 data science` |

### 觸發條件

- 所有智慧搜尋查詢都會自動觸發 Query Expansion（若 `queryExpander` 已配置）
- 提供 graceful degradation：擴展失敗時使用原始查詢，不影響搜尋功能
- 受 LLM Rate Limiter 限制（預設：60 burst, 30/hr refill, 180/day cap）
- Prompt 採用「有邊界的自由發揮」：固定結構化輸出，但允許少量高相關推論，而不是只做字面改寫

### 使用方式

```go
import "ntpu-linebot/internal/genai"

// 透過工廠函數建立 (自動配置故障轉移)
llmConfig := genai.LLMConfig{
    Gemini: genai.ProviderConfig{APIKey: geminiKey},
    Groq: genai.ProviderConfig{APIKey: groqKey},
    Cerebras: genai.ProviderConfig{APIKey: cerebrasKey},
    OpenAI: genai.ProviderConfig{APIKey: openaiKey, Endpoint: "http://localhost:1234/v1/", ExpanderModels: []string{"gpt-4o-mini"}},
    Providers: []genai.Provider{genai.ProviderGemini, genai.ProviderGroq, genai.ProviderCerebras, genai.ProviderOpenAI},
}
expander, err := genai.CreateQueryExpander(ctx, llmConfig)
if err != nil {
    return err
}
defer expander.Close()

// 擴展查詢
expanded, err := expander.Expand(ctx, "我想學 AWS")
// expanded = "AWS Amazon Web Services 雲端服務 雲端運算 cloud computing"
```

## 錯誤處理與重試

### 重試策略 (AWS Full Jitter)

所有 LLM 呼叫都走同一個 chain runner。暫時性錯誤（408/429/5xx/網路逾時）會先切換到下一個 provider/model；只有當沒有替代模型可用時，才對同一個模型使用 Full Jitter retry。這避免單一慢模型吃掉整個互動延遲預算，也保留單一供應商部署時的最後重試能力。

```
重試延遲 = random(0, min(cap, base * 2^attempt))

- base: 500ms
- cap: 3 秒
- per-attempt timeout: 5 秒
- MaxAttempts: 2 (僅最後模型/無替代模型時)
```

### 錯誤分類

| 錯誤類型 | 可重試 | 說明 |
|---------|--------|------|
| 429 RESOURCE_EXHAUSTED | ✅ | Rate limit，重試後可能成功 |
| 500+ Server Error | ✅ | 暫時性錯誤 |
| 400 Bad Request | ❌ | 請求格式錯誤 |
| 401/403 Auth Error | ❌ | 認證失敗 |
| Context Canceled | ❌ | 請求取消 |

### 故障轉移流程

1. **Model Rank Interleave**: 依 `NTPU_LLM_PROVIDERS` 順序先嘗試各 provider 的第一順位模型，再嘗試第二順位模型
2. **Fast Fallback**: 有替代模型時，暫時性錯誤直接切換到下一個 provider/model
3. **Last-Resort Retry**: 沒有替代模型時，才對同模型進行最多 2 次嘗試
4. **Graceful Degradation**: QueryExpander 全部失敗時，課程智慧搜尋會記錄錯誤並使用原始查詢繼續 BM25 搜尋

## 配置

### 環境變數

#### Enable Flag

| 變數名稱 | 預設值 | 說明 |
|---------|--------|------|
| `NTPU_LLM_ENABLED` | false | 是否啟用 LLM 功能（需搭配 API Key） |

#### LLM Provider 設定

| 變數名稱 | 說明 |
|---------|------|
| `NTPU_GEMINI_API_KEY` | Gemini API Key |
| `NTPU_GROQ_API_KEY` | Groq API Key |
| `NTPU_CEREBRAS_API_KEY` | Cerebras API Key |
| `NTPU_OPENAI_API_KEY` | OpenAI-Compatible API Key |
| `NTPU_OPENAI_ENDPOINT` | OpenAI-Compatible Endpoint URL |
| `NTPU_LLM_PROVIDERS` | 提供者順序（預設：gemini,groq,cerebras,openai）|

> **注意**: 需設定 `NTPU_LLM_ENABLED=true` 且至少一個 API Key。OpenAI-Compatible 需同時設定 API Key 和 Endpoint。

#### Model Configuration

模型使用逗號分隔，第一個為主要模型，其餘為備援模型。

| 變數名稱 | 預設值 |
|---------|--------|
| `NTPU_GEMINI_INTENT_MODELS` | gemini-3.5-flash-lite,gemini-3.1-flash-lite,gemma-4-31b-it,gemma-4-26b-a4b-it |
| `NTPU_GEMINI_EXPANDER_MODELS` | gemini-3.5-flash-lite,gemini-3.1-flash-lite,gemma-4-31b-it,gemma-4-26b-a4b-it |
| `NTPU_GROQ_INTENT_MODELS` | qwen/qwen3.8-27b,openai/gpt-oss-120b,openai/gpt-oss-20b |
| `NTPU_GROQ_EXPANDER_MODELS` | qwen/qwen3.8-27b,openai/gpt-oss-120b,openai/gpt-oss-20b |
| `NTPU_CEREBRAS_INTENT_MODELS` | qwen-3.8-27b,gpt-oss-120b |
| `NTPU_CEREBRAS_EXPANDER_MODELS` | qwen-3.8-27b,gpt-oss-120b |
| `NTPU_OPENAI_INTENT_MODELS` | (無預設值) |
| `NTPU_OPENAI_EXPANDER_MODELS` | (無預設值) |

#### Rate Limiting

| 變數名稱 | 預設值 | 說明 |
|---------|--------|------|
| `NTPU_LLM_RATE_BURST` | 60 | LLM 請求 burst 上限 |
| `NTPU_LLM_RATE_REFILL` | 30 | 每小時恢復 token 數 |
| `NTPU_LLM_RATE_DAILY` | 180 | 每日 LLM 請求上限 (0=無限制) |

### 獲取 API Key

- **Gemini**: https://aistudio.google.com/apikey
- **Groq**: https://console.groq.com/keys
- **Cerebras**: https://cloud.cerebras.ai/
- **OpenAI-Compatible**: 依服務而定（Ollama, LM Studio, vLLM 等）

## Metrics

| 指標名稱 | 類型 | 標籤 | 說明 |
|---------|------|------|------|
| `ntpu_llm_total` | Counter | provider, model, operation, status | LLM 嘗試總數 |
| `ntpu_llm_duration_seconds` | Histogram | provider, model, operation | LLM 嘗試延遲 |
| `ntpu_llm_fallback_total` | Counter | from_provider, from_model, to_provider, to_model, operation | 故障轉移 transition 次數 |
| `ntpu_llm_cooldown_total` | Counter | provider, model, kind, action | 模型 cooldown 事件 |
| `ntpu_rate_limiter_dropped_total` | Counter | limiter="llm" | 限流丟棄請求數 |

### 常用查詢

```promql
# Provider 成功率比較 (Gemini, Groq, Cerebras)
sum(rate(ntpu_llm_total{status="success"}[5m])) by (provider, model)
/ sum(rate(ntpu_llm_total[5m])) by (provider, model)

# 故障轉移頻率
sum(rate(ntpu_llm_fallback_total[1h])) by (from_provider, from_model, to_provider, to_model)

# P95 延遲 (by provider/model)
histogram_quantile(0.95, sum(rate(ntpu_llm_duration_seconds_bucket[5m])) by (le, provider, model))
```
