# Detectors

Each detector returns spans with a type, byte offsets and a score. All patterns use RE2 (Go `regexp`),
so matching time is linear and safe from ReDoS. Default data classes can be changed per detector in the
dashboard (`detector_overrides`).

## Built in

| ID | Pack | Method | Default class |
|---|---|---|---|
| `EMAIL` | global | simple RFC 5322 pattern | confidential |
| `PHONE` | global | international pattern, E.164 normalization, Indonesian `08xx`, `+62`, `62` | confidential |
| `CREDIT_CARD` | global | 13 to 19 digits, Luhn, issuer prefix and length, or a card word nearby | restricted |
| `IBAN` | global | pattern and mod 97 | confidential |
| `IP_ADDRESS` | global | IPv4 and IPv6 parse | internal |
| `URL_WITH_TOKEN` | global | URL with a query parameter named token, key, sig or secret | confidential |
| `HEALTH_TERMS` | global | EN and ID dictionaries in `detectors/packs/health_terms_*.txt` | restricted |
| `ID_NIK` | indonesia | 16 digits, province code 11 to 94, valid birth date (day plus 40 for women) | confidential |
| `ID_NPWP` | indonesia | 15 digits (dots and dashes) or 16 digits | confidential |
| `ID_KK` | indonesia | 16 digits and a "KK" or "kartu keluarga" word within 40 characters | confidential |
| `ID_BPJS` | indonesia | 13 digits and a "BPJS" word | confidential |
| `ID_BANK_ACCOUNT` | indonesia | 10 to 16 digits and a context word (rekening, BCA, BRI, Mandiri, BNI) | confidential |
| `ID_PLATE` | indonesia | plate pattern such as `B 1234 XYZ` | internal |
| `SECRET_*` | secrets | provider key patterns (AWS, GitHub, OpenAI, Anthropic, Slack, Stripe, Google), `PRIVATE_KEY` (PEM), `JWT`, `DB_CONNECTION` (URI with password), high entropy near a keyword | confidential |
| `PERSON`, `ORG`, `ADDRESS` | ner, indonesia | NER service, plus patterns and name lists in the indonesia pack | confidential (`ORG` internal) |

Enable packs with `privacy.detector_packs`. NER is optional: set `privacy.ner.enabled` and run the `ner`
service. If NER times out, the mode decides: Balanced continues with an alert, Strict returns 503.

## Custom detectors

Add them in the dashboard under Detectors, or with `POST /admin/v1/detectors/custom`.

* `pattern`: an RE2 regular expression. It is validated when saved.
* `dictionary`: a list of words.
* Each custom detector has an ID `CUSTOM_<NAME>` and a data class you choose.

Test before saving with `POST /admin/v1/detectors/custom/test` and a sample text. Samples are not stored.

## Accuracy

See [benchmarks.md](benchmarks.md) and [detector-accuracy.md](detector-accuracy.md). The benchmark data is
synthetic and the numbers are a ceiling, not a promise for your traffic. Always test on your own samples
and keep policies as a safety net.
