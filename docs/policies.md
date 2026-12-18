# Policies

A policy set is a YAML file. Edit it in the dashboard (draft, validate, publish, rollback) or point
`policies.files` in `weir.yaml` at a file. A published policy applies to new requests in under a second.

## DSL

```yaml
policy_set: default
policies:
  - name: block_secrets              # required, unique, lowercase letters, digits, underscore
    description: "Never send credentials"
    when:                            # all conditions must match (AND); a list means OR
      direction: input               # input (default) | output
      detection: [SECRET_API_KEY, PRIVATE_KEY]
      data_class: [restricted]
      provider_kind: [openai]
      provider: [openai]             # provider slug
      provider_posture: { zero_retention: [not_set, not_available] }
      application: [claims_assistant]
    then:
      action: block                  # block | route | tokenize | mask | allow
      target: chat_private           # required for route: a route name
      message: "Request contains credentials"
```

The validator rejects unknown fields, `route` without `target`, a target that does not exist and unknown
detector IDs.

## Evaluation

* All matching policies are collected. The action with the highest priority wins:
  `block > route > tokenize > mask > allow`. With equal actions the first in the file wins.
* If no policy matches, the rules of the privacy mode apply (below).
* A matching policy replaces the mode rules for that request. An `allow`, `mask` or `tokenize` policy can
  be more lenient than having none.
* Whatever the policy says, a model never receives data above its `max_class` after transformation.
  Tokenized data counts as `internal`.

## Data classes

The class of a request is the highest class of all detections and the `X-Weir-Data-Class` header.
Classes: `public`, `internal`, `confidential`, `restricted`. No detection means `public`.

Combination rule: a person name together with (`ID_NIK` or `ADDRESS`) and (`EMAIL` or `PHONE`) raises the
class to `restricted`.

## Modes

Used when no policy matches.

| Condition | Monitor | Balanced | Strict |
|---|---|---|---|
| public, internal | allow | allow | allow |
| confidential | log only | tokenize | tokenize only if the provider has zero retention `enabled` or `local_only`, else route to a local model or block |
| restricted | log only | route to the first local route, else block | route to a local route, else block |
| detector or NER error | allow with warning | allow with warning and alert (fail open) | 503 `privacy_check_unavailable` (fail closed) |
| output scan | log only | tokenize new data not present in the input | same, with the full answer buffered |

Balanced and Strict hold a streamed answer until it is complete, scan it, then send it. Monitor streams
straight through and records detections after the end. Answers over 8 MiB cannot be held: Strict rejects
with 503, other modes send them as is with the warning `output_not_checked`.

## Tokenization

Tokens look like `<<EMAIL_2c91a0f3>>`: the type plus 8 hex characters of an HMAC with the application
secret over the normalized value. The same value gets the same token within an application. On a clash in
one request the second token is extended to 12 characters. Tokens in the answer are replaced with the
original values. Unknown tokens are left alone and recorded as warnings.

## Examples

Block credentials:

```yaml
- name: block_secrets
  when: { detection: [SECRET_API_KEY, PRIVATE_KEY, DB_CONNECTION] }
  then: { action: block, message: "Request contains credentials" }
```

Keep Indonesian ID numbers on a local model:

```yaml
- name: nik_stays_local
  when: { detection: [ID_NIK, ID_NPWP, ID_BPJS] }
  then: { action: route, target: chat_private }
```

Tokenize contact data for one application:

```yaml
- name: support_contacts
  when:
    application: [support_bot]
    detection: [EMAIL, PHONE]
  then: { action: tokenize }
```

Do not send restricted data to providers without zero retention:

```yaml
- name: restricted_needs_zdr
  when:
    data_class: [restricted]
    provider_posture: { zero_retention: [not_set, not_available] }
  then: { action: block, message: "Provider has no zero retention" }
```

Use the simulator in the dashboard (`POST /admin/v1/simulate`) to test a text against an application
before you publish.
