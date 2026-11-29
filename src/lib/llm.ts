/**
 * 常见 OpenAI 兼容服务商的默认地址与模型。
 *
 * 只收录走 /chat/completions 的服务：这套配置的目标是「一把 key 一个地址」，
 * 原生 Anthropic / Gemini 协议不兼容，硬塞进来会在测试按钮上炸掉，不如不收。
 */
export interface LlmProviderPreset {
  key: string
  label: string
  baseUrl: string
  model: string
  /** 是否需要 API Key —— 本地 Ollama 不需要，前端据此调整提示文案 */
  needsKey: boolean
  hint: string
}

export const LLM_PROVIDERS: LlmProviderPreset[] = [
  {
    key: 'deepseek',
    label: 'DeepSeek',
    baseUrl: 'https://api.deepseek.com/v1',
    model: 'deepseek-chat',
    needsKey: true,
    hint: '国内直连，价格低，中文分镜描述够用',
  },
  {
    key: 'qwen',
    label: '通义千问（兼容模式）',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    model: 'qwen-plus',
    needsKey: true,
    hint: 'DashScope 的 OpenAI 兼容入口',
  },
  {
    key: 'moonshot',
    label: 'Kimi / Moonshot',
    baseUrl: 'https://api.moonshot.cn/v1',
    model: 'moonshot-v1-8k',
    needsKey: true,
    hint: '长上下文，适合整幕大纲转提示词',
  },
  {
    key: 'zhipu',
    label: '智谱 GLM',
    baseUrl: 'https://open.bigmodel.cn/api/paas/v4',
    model: 'glm-4-flash',
    needsKey: true,
    hint: 'glm-4-flash 有免费额度，适合先跑通',
  },
  {
    key: 'openai',
    label: 'OpenAI',
    baseUrl: 'https://api.openai.com/v1',
    model: 'gpt-4o-mini',
    needsKey: true,
    hint: '直连需要能访问境外网络',
  },
  {
    key: 'ollama',
    label: 'Ollama（本地）',
    baseUrl: 'http://127.0.0.1:11434/v1',
    model: 'qwen2.5:7b',
    needsKey: false,
    hint: '本机跑，不需要 key；模型名填 ollama list 里的名字',
  },
  {
    key: 'custom',
    label: '自定义 / 中转',
    baseUrl: '',
    model: '',
    needsKey: true,
    hint: '任何 OpenAI 兼容网关，地址给到 /v1 即可',
  },
]

export function providerLabel(key: string): string {
  return LLM_PROVIDERS.find((p) => p.key === key)?.label ?? key
}

export function providerPreset(key: string): LlmProviderPreset | undefined {
  return LLM_PROVIDERS.find((p) => p.key === key)
}
