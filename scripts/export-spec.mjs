// Exports provider data + conformance fixtures from the built TS package so
// every language port in packages/* can be verified against the reference.
import { writeFileSync, mkdirSync } from "node:fs";
import * as p from "../dist/providers.js";
import { parse } from "../dist/index.js";
import { normalize } from "../dist/normalize.js";
import { validate } from "../dist/validate.js";

const out = new URL("../packages/spec/", import.meta.url);
mkdirSync(out, { recursive: true });
const data = {
  hostAliases: p.HOST_ALIASES,
  paramAliases: p.ALIASES,
  providerDefinitions: p.PROVIDER_DEFINITIONS,
  reasoningModelUnsupported: [...p.REASONING_MODEL_UNSUPPORTED],
};
writeFileSync(new URL("data.json", out), `${JSON.stringify(data, null, 2)}\n`);

const hosts = [
  "api.openai.com",
  "api.anthropic.com",
  "generativelanguage.googleapis.com",
  "api.mistral.ai",
  "api.cohere.com",
  "bedrock-runtime.us-east-1.amazonaws.com",
  "openrouter.ai",
  "ai-gateway.vercel.sh",
  "api.x.ai",
  "openai",
  "anthropic",
  "google",
  "xai",
  "groq",
  "vercel/anthropic",
  "unknown.example.com",
];
const models = [
  "gpt-6-astra",
  "gpt-6.1-sol",
  "gpt-6.2-astra",
  "gpt-6.2-sol",
  "gpt-6.1-terra",
  "claude-fable-5-2",
  "claude-mythos-5-2",
  "gpt-4o",
  "o3",
  "claude-sonnet-5-5",
  "claude-haiku-5-5",
  "claude-opus-5-5",
  "gemini-4-argon",
  "grok-4.7",
  "kimi-k3",
  "glm-5.3",
  "anthropic/claude-sonnet-5.5",
  "openai/gpt-6-sol",
  "anthropic.claude-3-5-sonnet-20241022-v2:0",
  "amazon.nova-pro-v1:0",
  "meta.llama3-70b",
];
const params = [
  "",
  "temp=0.7",
  "temperature=3",
  "max=100",
  "max_tokens=-1",
  "effort=high",
  "effort=none&temp=0.5",
  "reasoning_effort=minimal",
  "cache=true",
  "cache=5m",
  "top_p=0.9&temperature=0.5",
  "topK=5",
  "top_k=5",
  "thinking=%7B%22type%22%3A%22adaptive%22%7D",
  "thinking=bad",
  "stream=maybe",
  "bogus=1",
  "logprobs=true",
  "seed=abc",
  "stop=a,b",
  "n=2&temp=1&top_p=0.95",
];
const inputs = hosts.flatMap((host) =>
  models.flatMap((model) =>
    params.map((query) => `llm://${host}/${model}${query ? `?${query}` : ""}`),
  ),
);

for (const [routes, queries] of [
  [
    [
      "openrouter/deepseek/deepseek-v4.1-flash-1214",
      "vercel/deepseek/deepseek-v4.1-flash-1214",
      "deepseek/deepseek-flash",
    ],
    ["effort=high&max=1024"],
  ],
  [
    [
      "openai/gpt-6.3-astra",
      "openrouter/openai/gpt-6.3-astra:batch",
      "vercel/openai/gpt-6.3-astra",
    ],
    [
      "effort=none",
      "effort=minimal",
      "effort=max&max=128000",
      "max_output_tokens=128001",
      "service_tier=ultrafast",
      "service_tier=fast",
    ],
  ],
  [
    [
      "meta/muse-ember-1.1",
      "openrouter/meta/muse-ember-1.1:free",
      "vercel/meta/muse-ember-1.1",
    ],
    ["effort=none", "effort=max"],
  ],
  [
    ["minimax/MiniMax-M4", "api.minimax.io/MiniMax-M3.1-Flash"],
    [
      "effort=none",
      "effort=minimal",
      "effort=max&max=4096",
      "thinking=%7B%22type%22%3A%22disabled%22%7D",
      "reasoning_split=false",
      "n=2",
    ],
  ],
  [
    [
      "openrouter/google/gemini-nano-banana-3",
      "vercel/google/gemini-nano-banana-3",
      "vercel/google/gemini-transcribe-1",
      "vercel/google/gemini-transcribe-live-1",
      "vercel/inworld/inworld-stt-1",
      "vercel/inworld/inworld-tts-2",
      "vercel/inworld/inworld-tts-2-flash",
    ],
    [""],
  ],
  [
    [
      "meta/muse-wonder-1.0",
      "meta/muse-ember-1.0",
      "meta/muse-spark-1.3",
      "api.meta.ai/muse-spark-1.2-contributor",
      "meta/muse-spark-1.3-contributor",
      "meta/muse-spark-1.1",
      "openrouter/meta/muse-spark-1.3",
      "openrouter/meta/muse-wonder",
      "openrouter/meta/muse-ember",
      "vercel/meta/muse-wonder-1.0",
    ],
    ["effort=none", "effort=minimal", "effort=max", "max=4096"],
  ],
  [
    [
      "cloudflare/@cf/deepseek-ai/deepseek-v4.1-flash-1017",
      "cloudflare/@cf/thinkingmachines/inkling-2-small",
      "api.cloudflare.com/@cf/zai-org/glm-5.3",
      "cloudflare/@cf/google/gemma-4-26b-a4b-it",
      "cloudflare/@cf/qwen/qwen3.8-27b",
    ],
    [
      "max=4096&temp=0.5",
      "effort=high",
      "effort=none",
      "effort=medium",
      "effort=xhigh",
      "bogus=1",
    ],
  ],
  [
    [
      "bedrock/global.amazon.ergo-1.0",
      "bedrock/us.amazon.ergo-1.0",
      "bedrock/global.moonshotai.kimi-k3.1",
      "bedrock/global.xai.grok-4.7",
    ],
    ["max=8192", "top_p=0.9"],
  ],
  [
    [
      "bedrock/global.amazon.ergo-1.0",
      "bedrock/us.amazon.ergo-1.0",
      "bedrock/amazon.nova-2-5-sonic",
      "bedrock/global.amazon.nova-2-lite-v1:0",
    ],
    ["cache=true", "cache=1h", "cache_control=ephemeral"],
  ],
  [
    [
      "cloudflare/@cf/deepseek-ai/deepseek-v4.1-flash-1017",
      "cloudflare/@cf/thinkingmachines/inkling-2-small",
    ],
    ["effort=auto"],
  ],
  [
    ["openrouter/amazon/ergo-1.0", "vercel/amazon/ergo-1.0"],
    ["max=8192", "effort=high"],
  ],

  [
    [
      "google/gemini-4-neon",
      "vertex/gemini-4-hydrogen",
      "openrouter/google/gemini-4-hydrogen",
      "vercel/google/gemini-4-neon",
      "google/gemini-4-carbon",
    ],
    [
      "effort=xhigh&max=1048576",
      "effort=minimal",
      "thinking_budget=32",
      "max=1048577",
      "presence_penalty=0",
      "n=2",
    ],
  ],
  [
    [
      "anthropic/claude-fable-5-2",
      "anthropic/claude-mythos-5-2",
      "openrouter/anthropic/claude-fable-5.2",
      "vercel/anthropic/claude-fable-5.2",
    ],
    [
      "effort=xhigh",
      "top_p=0.99",
      "top_p=1",
      "max=128001",
      "temp=0.5",
      "thinking=%7B%22type%22%3A%22adaptive%22%7D",
      "tool_choice=%7B%22type%22%3A%22any%22%7D",
    ],
  ],
  [
    [
      "alibaba/qwen4-max",
      "openrouter/qwen/qwen4-max",
      "vercel/alibaba/qwen4-max",
    ],
    [
      "effort=none",
      "thinking_budget=262144",
      "thinking_budget=foo",
      "thinking_budget=2.5",
      "thinking_budget=131072&effort=high",
    ],
  ],
  [
    [
      "moonshot/kimi-k3.1-pro",
      "openrouter/moonshotai/kimi-k3.1-pro",
      "vercel/moonshotai/kimi-k3.1-pro",
      "zai/glm-5.4",
    ],
    ["effort=max&max=131072", "effort=none", "temp=0.5"],
  ],
]) {
  for (const route of routes) {
    for (const query of queries) inputs.push(`llm://${route}?${query}`);
  }
}

const cases = inputs.map((input) => {
  const config = parse(input);
  const result = normalize(config, { verbose: true });
  return {
    input,
    parse: config,
    normalize: {
      config: result.config,
      provider: result.provider ?? null,
      subProvider: result.subProvider ?? null,
      changes: result.changes,
    },
    validate: validate(input),
    validateStrict: validate(input, { strict: true }),
  };
});
cases.push({ input: "http://api.openai.com/x", error: "scheme" });
const records = cases.map((entry) => JSON.stringify(entry)).join(",\n");
writeFileSync(new URL("fixtures.json", out), `[\n${records}\n]\n`);

for (const destination of [
  "go/data/data.json",
  "python/src/llm_strings/data.json",
  "ruby/lib/llm_strings/data.json",
  "rust/data/data.json",
]) {
  writeFileSync(
    new URL(`../${destination}`, out),
    `${JSON.stringify(data, null, 2)}\n`,
  );
}
console.log(`${cases.length} fixtures`);
