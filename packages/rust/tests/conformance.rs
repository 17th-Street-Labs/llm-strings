use llm_strings::*;
use serde_json::{json, Value};

#[test]
fn conformance_fixtures() {
    let path = concat!(env!("CARGO_MANIFEST_DIR"), "/../spec/fixtures.json");
    let Ok(text) = std::fs::read_to_string(path) else {
        panic!("fixtures not found at {path}; run from the monorepo checkout");
    };
    let cases: Vec<Value> = serde_json::from_str(&text).unwrap();
    let (mut pass, mut fail) = (0, 0);
    for c in &cases {
        let input = c["input"].as_str().unwrap();
        let mut errs: Vec<String> = vec![];
        if c.get("error").is_some() {
            if parse(input).is_ok() {
                errs.push("expected error".into());
            }
            if validate(input, &Default::default()).is_ok() {
                errs.push("validate expected error".into());
            }
        } else {
            let cfg = parse(input).unwrap();
            let got = serde_json::to_value(&cfg).unwrap();
            if got != c["parse"] || key_order(&got["params"]) != key_order(&c["parse"]["params"]) {
                errs.push(format!("parse: {got} != {}", c["parse"]));
            }
            let n = normalize(&cfg, &NormalizeOptions { verbose: true });
            let got = serde_json::to_value(&n).unwrap();
            let exp = &c["normalize"];
            if got != *exp
                || key_order(&got["config"]["params"]) != key_order(&exp["config"]["params"])
            {
                errs.push(format!("normalize: {got} != {exp}"));
            }
            let v = serde_json::to_value(validate(input, &Default::default()).unwrap()).unwrap();
            if v != c["validate"] {
                errs.push(format!("validate: {v} != {}", c["validate"]));
            }
            let v = serde_json::to_value(validate(input, &ValidateOptions { strict: true }).unwrap()).unwrap();
            if v != c["validateStrict"] {
                errs.push(format!("validateStrict: {v} != {}", c["validateStrict"]));
            }
        }
        if errs.is_empty() {
            pass += 1;
        } else {
            fail += 1;
            if fail <= 10 {
                eprintln!("FAIL {input}\n  {}", errs.join("\n  "));
            }
        }
    }
    eprintln!("fixtures: {pass} passed, {fail} failed of {}", cases.len());
    assert_eq!(fail, 0);
    assert_eq!(pass, cases.len());
}

fn key_order(v: &Value) -> Vec<String> {
    v.as_object().map(|o| o.keys().cloned().collect()).unwrap_or_default()
}

#[test]
fn roundtrip_build() {
    let cfg = parse("llm://app:sk-1@openai/gpt-6-astra?temp=0.7&stop=a+b").unwrap();
    assert_eq!(cfg.label.as_deref(), Some("app"));
    assert_eq!(cfg.params.get("stop"), Some("a b"));
    assert_eq!(build(&cfg), "llm://app:sk-1@api.openai.com/gpt-6-astra?temp=0.7&stop=a+b");
    assert_eq!(parse("http://x/y").unwrap_err().to_string(), "Invalid scheme: expected \"llm://\", got \"http://\"");
    let _ = json!(null);
}
