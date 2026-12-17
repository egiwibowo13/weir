# Detector accuracy: open problems

State after task T22b (14 December 2026). Numbers come from `docs/benchmarks.md`. All data is synthetic,
so none of this says how the detectors behave on real traffic.

## 0. Update after task T22c (17 December 2026)

Both targets are now met on the held out set, with the same NER service and model: precision of names
84.2%, sentences with nothing to find that had a detection 9 of 2000 (0.5%), names in no list found 98.5%.
What changed, all in Go and in the word lists, with no new model:

* General Indonesian and English vocabulary in `common_words.txt`, and words built from a listed base with
  an affix ("dibayarkan" from "bayar", base of four letters or more) count as everyday words.
* A name after a colon label (`nama:`) is taken in any case.
* NER results: a lone letter ("G" of a queue number "G-601") is no name, and a city is no name.
* NIK is unchanged (province 11 to 94, plan 8.1). A 16 digit order or ticket number that passes the NIK
  checks is still read as a NIK; the 9 remaining false alarms of the held out set are of this kind.

The held out set has only 16 negative templates, so 0% says little about real traffic. The history
below is kept for the open work that remains (items 3 and 4).

## 1. Two targets of T22b were not met (before T22c)

Held out set, with the NER service:

| Measure | Result | Target |
|---|---:|---:|
| Precision of names | 61.2% | at least 80% |
| Sentences with nothing to find that had a detection | 7.8% | at most 3% |

**Effect.** A false find is not harmless. With `tokenize` the model sees `<<PERSON_...>>` in place of an
ordinary word, with `mask` the word is gone, and the higher data class can get a request blocked or kept
local. A prompt that loses its verb or question word can be misunderstood.

**Cause.** The NER model `xx_ent_wiki_sm` is a small multilingual model. It tags Indonesian words as
names, mostly at the start of a sentence, such as "Bagaimana". Filtering these more aggressively was tried
and dropped, because it also dropped real names ("Fransiskus", "BUDI").

## 2. An Indonesian NER model was tried and not taken

`cahya/bert-base-indonesian-NER` (MIT, revision `a3a3fa494cf7555ef87f446af5e826de3ed181c0`), labels PER,
ORG and LOC, GPE, FAC mapped to PERSON, ORG and ADDRESS, run with transformers on CPU (8 cores), chunks of
512 tokens with a stride of 64.

| Measure | `xx_ent_wiki_sm` | Indonesian BERT |
|---|---:|---:|
| Precision of names, held out | 61.2% | 100% |
| Sentences with a false find, held out | 7.8% | 0.5% |
| Names that are in no list, found | 98.5% | 89.5% |
| 1,000 characters | 13 ms | 211 ms |
| 4,000 characters | 34 ms | 980 ms |
| 10,000 characters | 51 ms | 2.1 s |
| 50,000 characters | 0.24 s | 25 s |
| Image | 595 MB | 2.64 GB |
| Memory | 389 MB | 744 MB |

It meets every target, but it misses about one in ten unfamiliar names, and it cannot keep the default
`privacy.ner.timeout_ms` of 300 from about a few thousand characters on. A timeout means a failed privacy
check, so long requests would be refused in Strict mode or go out with a warning in Balanced mode.

## 3. Ideas for later

* Run the Indonesian model quantized (ONNX int8) or distilled, or on a GPU, and measure again.
* Try a cased Indonesian model, and other training data than NERGrit.
* Ask the BERT model only about what the small model found, to drop false finds at a low cost. Measure the
  effect on recall first.
* Add general Indonesian vocabulary (question words, verbs) to `detectors/packs/common_words.txt`. Take it
  from a dictionary, not from the misses of the held out set.
* Build a test set from real, anonymized traffic written by someone else.

## 4. Known gaps of the patterns

* "Jalan Melati 12" and "Jalan Melati 12 Bandung" are not taken whole: a bare house number needs a comma or a
  postal code after it.
* "Jl. Melati No. 5 Budi Santoso 40123", without a comma, gives no PERSON.
* A card number that passes Luhn, has no known issuer prefix and has no word for a card near it is not
  found.
* A list of phone numbers can leave the space inside a number open. No digit is left.
