# weir-ner

Finds people, organizations and places for the gateway (`PERSON`, `ORG`, `ADDRESS`).

- `POST /analyze` with `{"text": "...", "language": "id"}` returns `{"entities": [{"type", "start", "end", "score"}]}`.
  Offsets count Unicode code points. The language is optional.
- `GET /healthz`

Model: spaCy `xx_ent_wiki_sm` (CC BY-SA 3.0), multilingual. Its accuracy on Indonesian
text is limited: names written in lower case or at the start of a sentence are often
missed or cut short. An Indonesian model is planned for v0.2.

Test: `pip install -r requirements-dev.txt && pytest` in this folder.
