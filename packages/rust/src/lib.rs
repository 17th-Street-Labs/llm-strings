//! Parse, normalize and validate LLM connection strings of the form
//! `llm://[label[:apiKey]@]host/model[?params]`.
//!
//! ```
//! let cfg = llm_strings::parse("llm://openai/gpt-4o?temp=0.5&max=100").unwrap();
//! let n = llm_strings::normalize(&cfg, &Default::default());
//! assert_eq!(n.provider, Some("openai"));
//! assert_eq!(n.config.params.get("temperature"), Some("0.5"));
//! let issues = llm_strings::validate("llm://openai/gpt-4o?temperature=3", &Default::default()).unwrap();
//! assert_eq!(issues.len(), 1);
//! ```

mod jsnum;
mod normalize;
mod parse;
mod providers;
mod validate;

pub use normalize::{normalize, NormalizeChange, NormalizeOptions, NormalizeResult};
pub use parse::{build, parse, Error, LlmConnectionConfig, Params};
pub use providers::{
    bedrock_supports_caching, can_host_openai_models, detect_bedrock_model_family,
    detect_gateway_sub_provider, detect_provider, is_gateway_provider, is_reasoning_model,
    model_matches_family, provider_from_host_alias, resolve_host_alias, HostResolution,
};
pub use validate::{validate, Severity, ValidateOptions, ValidationIssue};
