# Security

## Threat model

Weir protects against sensitive data leaving to model providers by mistake or by policy gap. It does not
protect against a malicious operator with database access, a compromised host, or a provider that
ignores its own terms.

| Threat | Mitigation |
|---|---|
| Employees paste personal data or secrets into prompts | Detectors, policies, tokenization, local routing, blocking |
| Application leaks keys in prompts | `SECRET_*` detectors with a block policy |
| Stolen application key | Keys are stored as SHA256 hashes, revocable, with expiry, rate limits and budgets. Revoke applies within 30 seconds at worst |
| Stolen admin session | HttpOnly cookie, SameSite=Lax, CSRF token, 12 hour sessions, login lock after 5 failures per 15 minutes |
| Stolen database dump | Provider credentials and tokenization secrets are AES GCM encrypted with `WEIR_MASTER_KEY`. Passwords use argon2id. No prompt or response text is stored |
| Audit log tampering | Hash chained events, `POST /events/verify` and `weir verify-audit` |
| ReDoS through custom patterns | RE2 only |
| Detector or NER outage | Strict fails closed (503). Balanced fails open with a warning and an alert. Monitor allows |

Known limits:

* Detectors are pattern and dictionary based. They miss values they cannot recognize. See benchmarks.
* The hash chain has no secret key. Someone with write access to the database can recompute the whole
  chain, and verify cannot see the newest events being cut off the end.
* Some inputs are not scanned or can hide values: top level numeric API fields, exponent notation numbers,
  and tool call `arguments` that are not valid JSON (escapes such as `\u0040` can hide a value).
* Audit events can be lost in a crash while still queued. Strict rejects requests when the queue is full.
* Redis down means rate limits and budgets fail open in every mode. Privacy controls are not affected.
* Provider data policies are what you configure. Weir does not verify them.

## What is stored

Stored in Postgres:

* Configuration: providers (credentials encrypted), models, routes, applications, key hashes and the last four characters.
* Audit events: time, application, key, route, model, provider, mode, data class, **detection types and
  counts**, decision, matched rule names, policy version, token counts, cost, latencies, status, warnings,
  and a hash of the end user id (HMAC with the application secret).
* Admin actions: who, what, target.
* Usage counters per day, key and model. Alerts with messages that carry no sensitive data.
* Policy versions (the YAML you wrote).

## What is never stored

Prompt text, response text, detected values, API keys in clear, provider credentials in clear, and token
mappings (the standalone API returns the mapping to the caller and keeps nothing). Logs, metrics, traces
and error messages carry types and counts only. Spans carry route, provider, decision and duration.
Tests do not snapshot content.

In memory during a request: the original values needed to restore tokens in the answer. They are dropped
when the request ends.

Redis holds rebuildable counters and rate limit state only.

## Operating safely

* Keep `WEIR_MASTER_KEY` out of the repository and back it up separately from the database.
* Use a URL safe, strong `POSTGRES_PASSWORD`. Do not expose Postgres or Redis.
* Do not expose port 8081. Use TLS in front of both ports.
* Run `weir verify-audit` on a schedule.

Report vulnerabilities as described in [../SECURITY.md](../SECURITY.md).

## Mapping to OWASP GenAI Top 10 (LLM, 2026)

This is a starting point, not a certification. Check the current OWASP text, since the list changes.

| Risk area | How Weir helps | Not covered |
|---|---|---|
| Sensitive information disclosure | Input detection, tokenization, masking, local routing, blocking, output scan | Values the detectors do not recognize |
| Prompt injection | None directly. Output scan and block policies limit what leaks | Detecting or stopping injection |
| Supply chain | Weir pins no model. Provider posture is visible per provider | Vetting providers and models |
| Improper output handling | Output scan for sensitive data | Validating output for downstream code |
| Excessive agency | Policies by application, data class and provider | Tool permission control |
| System prompt leakage | Secrets detectors on input and output | Prompt design |
| Unbounded consumption | Rate limits (requests and tokens), budgets, usage and alerts | Provider side abuse |
| Logging and monitoring gaps | Tamper evident audit with types and counts, metrics, traces | Content level forensics by design |

## Mapping to UU PDP (Indonesia, Law 27 of 2022)

| Topic | How Weir helps |
|---|---|
| Personal data identification | Indonesian detectors (NIK, NPWP, KK, BPJS, bank account, plate) and NER for names and addresses |
| Data minimization | Tokenize or mask before data leaves, route sensitive data to local models |
| Security of processing | Encryption of credentials, access control, audit trail |
| Records and accountability | Audit events, usage, policy versions with notes, CSV export |
| Cross border transfer | Provider location and retention posture per provider, policies by provider |
| Breach and incident work | Alerts and a verifiable activity log |

## Disclaimer

These mappings are working notes and not legal advice. Ask a qualified lawyer or your data protection
officer how the law and the standards apply to you.
