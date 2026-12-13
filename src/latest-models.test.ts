import { describe, expect, it } from "vitest";
import { parse, build } from "./parse.js";
import { normalize } from "./normalize.js";
import { validate } from "./validate.js";
import { isJevModel } from "./providers.js";
import { createAiSdkProviderOptions } from "./ai-sdk.js";

describe("September 2026 models", () => {
  it.each([
    "llm://meta/muse-spark-1.3",
    "llm://openrouter/meta/muse-spark-1.3",
  ])("preserves Muse Spark 1.3 routes in %s", (url) => {
    expect(parse(build(parse(url))).model).toContain("muse-spark-1.3");
    expect(validate(url, { strict: true })).toEqual([]);
  });
  it.each([
    "openai/gpt-6.1-sol",
    "openrouter/openai/gpt-6.1-sol",
    "vercel/openai/gpt-6.1-sol",
  ])("supports GPT-6.1 Sol reasoning through %s", (route) => {
    const url = `llm://${route}?effort=max&max=4096&temp=0.5&logprobs=true`;
    const result = normalize(parse(url));
    expect(result.config.params).toMatchObject({
      reasoning_effort: "max",
      max_completion_tokens: "4096",
    });
    expect(result.config.params).not.toHaveProperty("temperature");
    expect(result.config.params).not.toHaveProperty("logprobs");
    expect(validate(url, { strict: true })).toEqual([]);
    for (const effort of ["none", "minimal"]) {
      expect(validate(`llm://${route}?effort=${effort}`)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({
            param: "reasoning_effort",
            severity: "error",
          }),
        ]),
      );
    }
  });

  it.each([
    "anthropic/claude-sonnet-5-5",
    "openrouter/anthropic/claude-sonnet-5.5",
    "vercel/anthropic/claude-sonnet-5.5",
  ])("supports Claude Sonnet 5.5 through %s", (route) => {
    const base = `llm://${route}`;
    const betweenTools = build({
      ...parse(base),
      params: {
        thinking: JSON.stringify({ type: "between_tools" }),
        effort: "high",
      },
    });
    expect(validate(betweenTools, { strict: true })).toEqual([]);
    expect(
      validate(
        build({
          ...parse(base),
          params: { tool_choice: JSON.stringify({ type: "auto" }) },
        }),
        { strict: true },
      ),
    ).toEqual([]);
    if (route.startsWith("anthropic/")) {
      expect(
        createAiSdkProviderOptions(betweenTools).providerOptions,
      ).toMatchObject({
        anthropic: { thinking: { type: "between_tools" } },
      });
    }
    expect(
      validate(
        build({
          ...parse(base),
          params: {
            thinking: JSON.stringify({ type: "between_tools" }),
            effort: "max",
          },
        }),
      ),
    ).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ param: "thinking", severity: "error" }),
      ]),
    );
    for (const params of [
      { thinking: JSON.stringify({ type: "disabled" }) },
      { thinking: JSON.stringify({ type: "enabled", budget_tokens: 1024 }) },
      { tool_choice: JSON.stringify({ type: "any" }) },
      { temp: "0.5" },
      { top_k: "40" },
    ] as Record<string, string>[]) {
      const url = build({ ...parse(base), params });
      expect(validate(url)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({ severity: "error" }),
        ]),
      );
    }
  });

  it.each(["gpt-6-sol", "gpt-6-luna"])(
    "preserves sampling only without reasoning for %s",
    (model) => {
      for (const host of ["openai", "openrouter", "vercel"]) {
        const route = host === "openai" ? model : `openai/${model}`;
        const result = normalize(
          parse(
            `llm://${host}/${route}?temp=0.5&reasoningEffort=none&top_p=0.8&logprobs=true`,
          ),
        );
        expect(result.config.params).toMatchObject({
          temperature: "0.5",
          top_p: "0.8",
          logprobs: "true",
        });
        expect(
          normalize(
            parse(`llm://${host}/${route}?effort=high&temp=0.5&logprobs=true`),
          ).config.params,
        ).not.toHaveProperty("logprobs");
      }
    },
  );
  it.each(["grok", "xai", "openrouter/x-ai", "vercel/xai"])(
    "validates Grok effort via %s",
    (route) => {
      expect(validate(`llm://${route}/grok-4.7?effort=xhigh`)).toEqual([]);
      expect(validate(`llm://${route}/grok-4.7?effort=none`)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({ severity: "error" }),
        ]),
      );
    },
  );
  it.each(["claude-fable-5-1", "claude-opus-5-5"])(
    "supports adaptive thinking for %s",
    (model) => {
      const url = build({
        host: "api.anthropic.com",
        model,
        params: { thinking: JSON.stringify({ type: "adaptive" }) },
      });
      expect(validate(url, { strict: true })).toEqual([]);
      expect(createAiSdkProviderOptions(url).providerOptions).toMatchObject({
        anthropic: { thinking: { type: "adaptive" } },
      });
      expect(validate(url.replace("adaptive", "disabled"))).toEqual(
        expect.arrayContaining([
          expect.objectContaining({ severity: "error" }),
        ]),
      );
    },
  );
  it("preserves and identifies Jev decision routes", () => {
    const url = "llm://openrouter/typesafe/jev-1.13";
    expect(parse(build(parse(url))).model).toBe("typesafe/jev-1.13");
    expect(isJevModel(parse(url).model)).toBe(true);
    expect(isJevModel("~typesafe/jev-latest")).toBe(true);
    expect(isJevModel("other/jev-1.13")).toBe(false);
    expect(validate(url, { strict: true })).toEqual([]);
    expect(validate(`${url}?temp=0.5`)[0].severity).toBe("error");
  });
});

// Official provider documentation and public gateway catalogs checked 2026-10-20.
describe("October frontier models", () => {
  it.each([
    "google/gemini-4-argon",
    "vertex/gemini-4-argon",
    "openrouter/google/gemini-4-argon",
    "vercel/google/gemini-4-argon",
  ])(
    "validates Argon thinking and preserves long output limits through %s",
    (route) => {
      expect(
        validate(`llm://${route}?effort=medium&max=262144`, { strict: true }),
      ).toEqual([]);
      for (const effort of ["none", "minimal", "xhigh", "max"]) {
        expect(validate(`llm://${route}?effort=${effort}`)).toEqual(
          expect.arrayContaining([
            expect.objectContaining({ severity: "error" }),
          ]),
        );
      }
      if (route.startsWith("google/") || route.startsWith("vertex/")) {
        const key = route.startsWith("vertex/") ? "vertex" : "google";
        expect(
          createAiSdkProviderOptions(`llm://${route}?effort=high`)
            .providerOptions,
        ).toMatchObject({
          [key]: { thinkingConfig: { thinkingLevel: "high" } },
        });
      }
    },
  );

  it.each([
    "anthropic/claude-haiku-5-5",
    "openrouter/anthropic/claude-haiku-5.5",
    "vercel/anthropic/claude-haiku-5.5",
  ])(
    "handles Haiku's distinct thinking and sampling contract through %s",
    (route) => {
      const url = (params: Record<string, string>) =>
        build({ ...parse(`llm://${route}`), params });
      for (const params of [
        {
          effort: "max",
          thinking: '{"type":"adaptive","display":"summarized"}',
        },
        { effort: "high", thinking: '{"type":"disabled"}' },
        { top_p: "0.99" },
        { temp: "1.0" },
        { tool_choice: '{"type":"any"}' },
      ] as Record<string, string>[])
        expect(validate(url(params), { strict: true })).toEqual([]);
      for (const params of [
        { effort: "max", thinking: '{"type":"disabled"}' },
        { effort: "xhigh", thinking: '{"type":"disabled"}' },
        { thinking: '{"type":"enabled","budget_tokens":1024}' },
        { thinking: '{"type":"between_tools"}' },
        { thinking: '{"type":"adaptive","budget_tokens":1024}' },
        { thinking: "null" },
        { thinking: "[]" },
        { thinking: "{" },
        { temp: "0.5" },
        { top_p: "1" },
        { top_k: "1" },
      ] as Record<string, string>[])
        expect(validate(url(params))).toEqual(
          expect.arrayContaining([
            expect.objectContaining({ severity: "error" }),
          ]),
        );
      if (route.startsWith("anthropic/")) {
        expect(
          createAiSdkProviderOptions(
            url({ thinking: '{"type":"disabled"}', effort: "low" }),
          ).providerOptions,
        ).toMatchObject({
          anthropic: { thinking: { type: "disabled" }, effort: "low" },
        });
      }
    },
  );

  it.each([
    "moonshot/kimi-k3",
    "openrouter/moonshotai/kimi-k3",
    "vercel/moonshotai/kimi-k3",
  ])("supports Kimi K3 through %s", (route) => {
    const url = `llm://${route}?effort=low&max=131072`;
    expect(validate(url, { strict: true })).toEqual([]);
    const native = route.startsWith("moonshot/");
    expect(normalize(parse(url)).config.params).toMatchObject({
      reasoning_effort: "low",
      [native ? "max_completion_tokens" : "max_tokens"]: "131072",
    });
    for (const query of [
      "effort=none",
      "effort=medium",
      "effort=xhigh",
      "temp=0.5",
      "top_p=1",
    ]) {
      expect(validate(`llm://${route}?${query}`)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({ severity: "error" }),
        ]),
      );
    }
    if (native) {
      expect(createAiSdkProviderOptions(url).providerOptions).toMatchObject({
        moonshotai: { reasoningEffort: "low", maxCompletionTokens: 131072 },
      });
      expect(validate(`llm://${route}?max=1048577`)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({
            param: "max_completion_tokens",
            severity: "error",
          }),
        ]),
      );
    }
  });

  it("supports DeepSeek's native Flash alias and thinking option", () => {
    const url = build({
      ...parse("llm://deepseek/deepseek-flash"),
      params: {
        thinking: '{"type":"enabled"}',
        effort: "low",
        max: "65536",
      },
    });
    expect(validate(url, { strict: true })).toEqual([]);
    expect(createAiSdkProviderOptions(url).providerOptions).toMatchObject({
      deepseek: { reasoningEffort: "low", thinking: { type: "enabled" } },
    });
  });

  it.each([
    "zai/glm-5.3",
    "api.z.ai/glm-5.3",
    "openrouter/z-ai/glm-5.3",
    "vercel/zai/glm-5.3",
  ])("validates GLM-5.3 through %s", (route) => {
    for (const effort of ["low", "high", "max"]) {
      expect(
        validate(`llm://${route}?effort=${effort}&max=4096`, { strict: true }),
      ).toEqual([]);
    }
    for (const effort of ["none", "minimal", "medium", "xhigh"]) {
      expect(validate(`llm://${route}?effort=${effort}`)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({
            param: "reasoning_effort",
            severity: "error",
          }),
        ]),
      );
    }
    const url = build({
      ...parse(`llm://${route}`),
      params: { thinking: '{"type":"disabled"}' },
    });
    expect(validate(url)).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ param: "thinking", severity: "error" }),
      ]),
    );
    if (route.startsWith("zai/")) {
      const enabled = build({
        ...parse(url),
        params: { effort: "high", thinking: '{"type":"enabled"}' },
      });
      expect(normalize(parse(enabled))).toMatchObject({
        provider: "zai",
        config: { params: { reasoning_effort: "high" } },
      });
      expect(createAiSdkProviderOptions(enabled).providerOptions).toMatchObject(
        { zai: { reasoningEffort: "high", thinking: { type: "enabled" } } },
      );
      expect(validate(enabled, { strict: true })).toEqual([]);
    }
  });

  it("rejects disabled Kimi K3 thinking and preserves fixed defaults", () => {
    const url = build({
      ...parse("llm://moonshot/kimi-k3"),
      params: { thinking: '{"type":"disabled"}' },
    });
    expect(validate(url)).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ param: "thinking", severity: "error" }),
      ]),
    );
    const enabled = build({
      ...parse(url),
      params: {
        thinking: '{"type":"enabled"}',
        top_p: "0.95",
        temp: "1",
        n: "1",
      },
    });
    expect(validate(enabled, { strict: true })).toEqual([]);
    expect(createAiSdkProviderOptions(enabled).providerOptions).toMatchObject({
      moonshotai: { thinking: { type: "enabled" } },
    });
  });

  it("accepts GPT-6.1 Sol ultrafast processing", () => {
    const url = "llm://openai/gpt-6.1-sol?service_tier=ultrafast&effort=low";
    expect(validate(url, { strict: true })).toEqual([]);
    expect(createAiSdkProviderOptions(url).providerOptions).toMatchObject({
      openai: { serviceTier: "ultrafast" },
    });
  });

  it.each([
    "mistral/mistral-large-4",
    "openrouter/mistralai/mistral-large-4-0",
    "vercel/mistral/mistral-large-4",
    "openrouter/deepseek/deepseek-v4.1-flash-1017",
    "vercel/deepseek/deepseek-v4.1-flash-1017",
    "openrouter/qwen/qwen3.8-max-prime",
    "vercel/alibaba/qwen3.8-max-prime",
    "openrouter/z-ai/glm-5.3",
    "vercel/zai/glm-5.3",
    "openrouter/z-ai/glm-5.3-flashx",
    "vercel/zai/glm-5.3-flashx",
  ])("preserves verified lab route %s", (route) => {
    const url = `llm://${route}?max=4096`;
    expect(build(parse(url))).toContain(parse(url).model);
    expect(normalize(parse(url)).config.params.max_tokens).toBe("4096");
    expect(validate(url, { strict: true })).toEqual([]);
  });

  it("does not apply new model rules to unrelated families", () => {
    expect(validate("llm://google/gemini-3.6-flash?effort=minimal")).toEqual(
      [],
    );
    expect(validate("llm://moonshot/kimi-k2.6?effort=medium&temp=0.5")).toEqual(
      [],
    );
  });
});

describe("November model API contracts", () => {
  it.each(["openai", "openrouter/openai", "vercel/openai"])(
    "normalizes GPT-6.2 and Terra through %s",
    (host) => {
      for (const model of ["gpt-6.2-astra", "gpt-6.2-sol"]) {
        const base = `llm://${host}/${model}`;
        const url = `${base}?effort=max&max=4096&temp=0.5&logprobs=true`;
        expect(normalize(parse(url)).config.params).toEqual({
          reasoning_effort: "max",
          max_completion_tokens: "4096",
        });
        expect(validate(url, { strict: true })).toEqual([]);
        expect(validate(`${base}?effort=none`)).toMatchObject([
          { param: "reasoning_effort", severity: "error" },
        ]);
      }
      const terra = `llm://${host}/gpt-6.1-terra`;
      expect(validate(`${terra}?effort=minimal`)).toMatchObject([
        { param: "reasoning_effort", severity: "error" },
      ]);
      expect(
        normalize(parse(`${terra}?effort=none&temp=0.5&logprobs=true`)).config
          .params,
      ).toMatchObject({ temperature: "0.5", logprobs: "true" });
    },
  );

  it.each(["google", "vertex", "openrouter/google", "vercel/google"])(
    "validates Gemini 4 thinking controls through %s",
    (host) => {
      for (const model of ["gemini-4-neon", "gemini-4-hydrogen"]) {
        const base = `llm://${host}/${model}`;
        expect(
          validate(`${base}?effort=xhigh&max=1048576`, { strict: true }),
        ).toEqual([]);
        for (const query of [
          "effort=minimal",
          "thinking_budget=400",
          "max=1048577",
          "n=2",
          "presence_penalty=0",
        ]) {
          expect(validate(`${base}?${query}`)).toMatchObject([
            { severity: "error" },
          ]);
        }
        if (host === "google" || host === "vertex") {
          expect(
            createAiSdkProviderOptions(`${base}?effort=xhigh`).providerOptions,
          ).toMatchObject({
            [host]: { thinkingConfig: { thinkingLevel: "xhigh" } },
          });
        }
      }
      expect(
        validate(`llm://${host}/gemini-4-carbon?effort=xhigh`),
      ).toMatchObject([{ severity: "error" }]);
    },
  );

  it.each([
    "anthropic/claude-fable-5-2",
    "anthropic/claude-mythos-5-2",
    "openrouter/anthropic/claude-fable-5.2",
    "vercel/anthropic/claude-fable-5.2",
  ])("checks adaptive thinking and sampling for %s", (route) => {
    const base = parse(`llm://${route}`);
    const url = (params: Record<string, string>) => build({ ...base, params });
    const valid = url({
      effort: "xhigh",
      thinking: '{"type":"adaptive"}',
      top_p: "0.99",
    });
    expect(validate(valid, { strict: true })).toEqual([]);
    for (const params of [
      { thinking: '{"type":"disabled"}' },
      { tool_choice: '{"type":"any"}' },
      { max: "128001" },
      { temp: "0.5" },
      { top_p: "1" },
      { top_k: "40" },
    ] as Record<string, string>[]) {
      expect(validate(url(params))).toMatchObject([{ severity: "error" }]);
    }
  });

  it("validates native Qwen4 Max reasoning controls", () => {
    const url = "llm://alibaba/qwen4-max";
    expect(validate(`${url}?effort=none`, { strict: true })).toEqual([]);
    expect(validate(`${url}?thinking_budget=262144`, { strict: true })).toEqual(
      [],
    );
    for (const query of [
      "thinking_budget=0",
      "thinking_budget=2.5",
      "thinking_budget=262145",
      "thinking_budget=1024&effort=low",
    ]) {
      expect(validate(`${url}?${query}`)).toMatchObject([
        { param: "thinking_budget", severity: "error" },
      ]);
    }
  });

  it.each([
    "moonshot/kimi-k3.1-pro",
    "openrouter/moonshotai/kimi-k3.1-pro",
    "vercel/moonshotai/kimi-k3.1-pro",
  ])("validates Kimi K3.1 Pro through %s", (route) => {
    expect(
      validate(`llm://${route}?effort=max&max=131072`, { strict: true }),
    ).toEqual([]);
    expect(validate(`llm://${route}?effort=none`)).toMatchObject([
      { severity: "error" },
    ]);
  });

  it("preserves GLM-5.4 and verified Qwen4 gateway IDs", () => {
    for (const route of [
      "zai/glm-5.4",
      "openrouter/qwen/qwen4-max",
      "vercel/alibaba/qwen4-max",
    ]) {
      const url = `llm://${route}?max=4096`;
      expect(parse(build(parse(url))).model).toBe(parse(url).model);
      expect(validate(url, { strict: true })).toEqual([]);
    }
  });
});

describe("December model routes", () => {
  it.each(["muse-wonder-1.0", "muse-ember-1.0", "muse-spark-1.3"])(
    "supports native reasoning for %s",
    (model) => {
      const route = `llm://meta/${model}`;
      const url = `${route}?effort=max&max_completion_tokens=4096`;
      expect(validate(url, { strict: true })).toEqual([]);
      expect(createAiSdkProviderOptions(url).providerOptions).toEqual({
        meta: { reasoningEffort: "max", maxCompletionTokens: 4096 },
      });
      expect(validate(`${route}?effort=none`)).toMatchObject([
        { param: "reasoning_effort", severity: "error" },
      ]);
    },
  );

  it.each(["muse-spark-1.1", "muse-spark-1.2", "muse-spark-1.3-contributor"])(
    "retains legacy Muse settings for %s",
    (model) => {
      expect(validate(`llm://meta/${model}?effort=xhigh`)).toEqual([]);
      expect(validate(`llm://meta/${model}?effort=max`)).toMatchObject([
        { param: "reasoning_effort", severity: "error" },
      ]);
    },
  );

  it.each(["cloudflare", "api.cloudflare.com"])(
    "preserves the Workers AI model namespace through %s",
    (host) => {
      const model = "@cf/deepseek-ai/deepseek-v4.1-flash-1017";
      const url = `llm://${host}/${model}?effort=high&max=8192`;
      expect(parse(url).host).toBe("api.cloudflare.com");
      expect(parse(build(parse(url))).model).toBe(model);
      expect(normalize(parse(url))).toMatchObject({
        provider: "cloudflare",
        config: { params: { reasoning_effort: "high", max_tokens: "8192" } },
      });
      expect(validate(url, { strict: true })).toEqual([]);
      expect(createAiSdkProviderOptions(url).providerOptions).toEqual({
        cloudflare: { reasoningEffort: "high" },
      });
      expect(
        createAiSdkProviderOptions(`llm://${host}/${model}?effort=none`)
          .providerOptions,
      ).toEqual({ cloudflare: { reasoningEffort: null } });
      for (const effort of ["auto", "minimal", "medium", "xhigh", "max"]) {
        expect(
          validate(`llm://${host}/${model}?effort=${effort}`, { strict: true }),
        ).toEqual([]);
      }
    },
  );

  it.each([
    "global.amazon.ergo-1.0",
    "us.amazon.ergo-1.0",
    "global.moonshotai.kimi-k3.1",
    "global.xai.grok-4.7",
  ])("keeps the Bedrock profile and Converse params for %s", (model) => {
    const url = `llm://bedrock/${model}?max=8192`;
    expect(parse(build(parse(url))).model).toBe(model);
    expect(normalize(parse(url))).toMatchObject({
      provider: "bedrock",
      config: { params: { maxTokens: "8192" } },
    });
    expect(validate(url, { strict: true })).toEqual([]);
  });

  it("accepts Inkling 2 Small reasoning compatibility aliases", () => {
    const route = "llm://cloudflare/@cf/thinkingmachines/inkling-2-small";
    for (const effort of ["max", "minimal", "medium", "auto", "xhigh"]) {
      expect(validate(`${route}?effort=${effort}`, { strict: true })).toEqual(
        [],
      );
    }
    expect(
      createAiSdkProviderOptions(`${route}?effort=auto`).providerOptions,
    ).toEqual({
      cloudflare: { reasoningEffort: "high" },
    });
  });

  it.each(["global.amazon.ergo-1.0", "us.amazon.ergo-1.0"])(
    "uses the model-default cache TTL for %s",
    (model) => {
      const route = `llm://bedrock/${model}`;
      expect(normalize(parse(`${route}?cache=true`)).config.params).toEqual({
        cache_control: "ephemeral",
      });
      expect(validate(`${route}?cache=true`, { strict: true })).toEqual([]);
      expect(validate(`${route}?cache=1h`)).toMatchObject([
        { param: "cache_ttl", severity: "error" },
      ]);
    },
  );

  it("keeps Nova Sonic out of the text prompt cache rule", () => {
    const config = parse("llm://bedrock/amazon.nova-2-5-sonic?cache=true");
    expect(normalize(config).config.params).toEqual({});
  });
});

describe("December 2026 model additions", () => {
  it.each([
    "openai/gpt-6.3-astra",
    "openrouter/openai/gpt-6.3-astra:batch",
    "vercel/openai/gpt-6.3-astra",
  ])("enforces Astra 6.3 reasoning and output limits on %s", (route) => {
    const url = `llm://${route}`;
    expect(
      validate(`${url}?effort=xhigh&max=128000`, { strict: true }),
    ).toEqual([]);
    for (const query of [
      "effort=none",
      "effort=minimal",
      "max_output_tokens=128001",
    ]) {
      expect(validate(`${url}?${query}`)).toMatchObject([
        { severity: "error" },
      ]);
    }
  });

  it("rejects Ultrafast for native Astra 6.3", () => {
    const url = "llm://openai/gpt-6.3-astra";
    expect(validate(`${url}?service_tier=ultrafast`)).toMatchObject([
      { param: "service_tier", severity: "error" },
    ]);
    expect(validate(`${url}?service_tier=fast`, { strict: true })).toEqual([]);
  });

  it("enforces direct Muse Ember 1.1 reasoning", () => {
    const url = "llm://meta/muse-ember-1.1";
    expect(validate(`${url}?effort=max`, { strict: true })).toEqual([]);
    expect(validate(`${url}?effort=none`)).toMatchObject([
      { param: "reasoning_effort", severity: "error" },
    ]);
  });

  it.each(["minimax", "api.minimax.io"])(
    "normalizes MiniMax Chat Completions parameters through %s",
    (host) => {
      const url = `llm://${host}/MiniMax-M4`;
      expect(normalize(parse(`${url}?max=4096&effort=max`))).toMatchObject({
        provider: "minimax",
        config: {
          params: { max_completion_tokens: "4096", reasoning_effort: "max" },
        },
      });
      expect(validate(`${url}?max=4096&effort=max`, { strict: true })).toEqual(
        [],
      );
      expect(createAiSdkProviderOptions(url).provider).toBe("minimax");
      for (const query of [
        "effort=none",
        "effort=minimal",
        "reasoning_split=false",
        "thinking=%7B%22type%22%3A%22disabled%22%7D",
        "n=2",
      ]) {
        expect(validate(`${url}?${query}`)).toMatchObject([
          { severity: "error" },
        ]);
      }
    },
  );
});
