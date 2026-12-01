# November 2026 model support

The library preserves model IDs and validates the settings it can check locally.
The routes below were checked against public provider docs and gateway catalogs
on November 30, 2026. Account access and inference were outside the audit.

| Provider | Native model ID | Validation and normalization |
| --- | --- | --- |
| OpenAI | `gpt-6.2-astra`, `gpt-6.2-sol` | Effort is `low`, `medium`, `high`, `xhigh`, or `max`. The library maps `max` to `max_completion_tokens` and drops unsupported sampling and log-probability settings. Both models support `service_tier=ultrafast` on the Responses API. |
| OpenAI | `gpt-6.1-terra` | Also accepts `effort=none`, which preserves temperature, top-p, and log-probability settings. |
| Anthropic | `claude-fable-5-2`, `claude-mythos-5-2` | Adaptive thinking is always on. Accepts `tool_choice` types `auto` and `none`, and up to 128,000 output tokens. Omit sampling parameters, or use `temperature=1` or `top_p=0.99` individually. Mythos requires verified access. |
| Google | `gemini-4-neon`, `gemini-4-hydrogen` | Supports `low`, `medium`, `high`, and `xhigh` thinking levels, with no token-based thinking budget. Input and output share the 1,048,576-token context. Output above 65,536 tokens requires the provider's long-decode workflow. |
| Google | `gemini-4-carbon`, `gemini-4-argon` | Supports `low`, `medium`, and `high` thinking levels. These models share the same overall token ceiling as Neon and Hydrogen. |
| Moonshot | `kimi-k3.1-pro` | Supports `low`, `high`, and `max` effort. Native `max` maps to `max_completion_tokens`. |
| Alibaba | `qwen4-max` | Native `thinking_budget` accepts integers from 1 to 262,144. Use a budget or `effort` for a request. |
| Z.ai | `glm-5.4` | Preserves the Coding Plan model ID. Configure the client's Coding Plan API base path separately. |

## Official references

- [GPT-6.2 Astra](https://developers.openai.com/api/docs/models/gpt-6.2-astra), [GPT-6.2 Sol](https://developers.openai.com/api/docs/models/gpt-6.2-sol), [GPT-6.1 Terra](https://developers.openai.com/api/docs/models/gpt-6.1-terra), [GPT-6.2 system card](https://deploymentsafety.openai.com/gpt-6-2-astra-sol/internal-deployment-of-gpt-6.2-astra-and-gpt-6.2-sol), [OpenAI parameter compatibility](https://developers.openai.com/api/docs/guides/deployment-checklist)
- [Anthropic model system cards](https://www.anthropic.com/system-cards), [Fable and Mythos API migration guide](https://platform.claude.com/docs/en/models/fable-5-2/migration-guide), [Bedrock Fable model card](https://docs.aws.amazon.com/bedrock/latest/userguide/model-card-anthropic-claude-fable-5-2.html)
- [Gemini model cards](https://ai.google.dev/gemini-api/docs/models), [Gemini thinking levels](https://ai.google.dev/gemini-api/docs/thinking), [Gemini 4 Neon developer guide](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/guides/gemini-4-neon)
- [Moonshot's Kimi K3.1 Pro model card](https://huggingface.co/moonshotai/Kimi-K3.1-Pro)
- [Alibaba model releases](https://www.alibabacloud.com/help/en/model-studio/newly-released-models), [Alibaba Chat Completions parameters](https://docs.modelstudio.console.alibabacloud.com/en/model-studio/qwen-api-via-openai-chat-completions)
- [GLM-5.4 model docs](https://docs.z.ai/guides/llm/glm-5.4)

## Verified gateway IDs

Both gateways list `openai/gpt-6.2-astra`, `openai/gpt-6.2-sol`,
`openai/gpt-6.1-terra`, `anthropic/claude-fable-5.2`,
`google/gemini-4-carbon`, `google/gemini-4-neon`,
`google/gemini-4-hydrogen`, and `moonshotai/kimi-k3.1-pro`.
OpenRouter lists `qwen/qwen4-max`. Vercel lists `alibaba/qwen4-max`.
Bedrock lists `global.anthropic.claude-fable-5-2`.

[OpenRouter public catalog](https://openrouter.ai/api/v1/models) ·
[Vercel public catalog](https://ai-gateway.vercel.sh/v1/models)
