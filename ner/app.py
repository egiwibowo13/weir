"""NER service of Weir: finds people, organizations and places in free text.

The text is personal data. It is never logged and never echoed in an error.
"""

import logging
import re
from contextlib import asynccontextmanager

from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from presidio_analyzer import AnalyzerEngine, RecognizerRegistry
from presidio_analyzer.nlp_engine import NlpEngineProvider
from presidio_analyzer.predefined_recognizers import SpacyRecognizer
from pydantic import BaseModel, Field

MODEL = "xx_ent_wiki_sm"  # the official multilingual spaCy model with NER
LANGUAGE = "xx"
MAX_TEXT = 200_000  # characters; the gateway sends smaller chunks

# Presidio name to the type the gateway knows.
TYPES = {"PERSON": "PERSON", "ORGANIZATION": "ORG", "LOCATION": "ADDRESS"}

# The multilingual model often tags Indonesian greetings and filler words,
# mostly at the start of a sentence. None of these is used as a name. Words that
# can be a name, such as "kasih", must stay out of this list.
FILLER = frozenset(
    """halo hai hello hi nama saya kami tolong mohon dibantu minta mau cek klaim atas dengan untuk
    dan yang di ke dari ya baik pak bu bapak ibu kak mbak mas
    no nomor terimakasih""".split()
)
# Dropped only as a whole: "Selamat" alone is a common given name.
PHRASES = ("terima kasih", "selamat pagi", "selamat siang", "selamat sore", "selamat malam")
STREET = re.compile(r"(?i)^(jalan|jln|jl|gang|gg|komplek|kompleks|perumahan)\b")
WORD = re.compile(r"\S+")

log = logging.getLogger("weir-ner")
logging.getLogger("presidio-analyzer").setLevel(logging.ERROR)


class AnalyzeRequest(BaseModel):
    text: str = Field(max_length=MAX_TEXT)
    language: str | None = None  # accepted; the model is multilingual


def clean(text: str, start: int, end: int, kind: str):
    """Cuts filler words off the edges of an entity. Returns (start, end, type),
    or None when nothing is left."""
    words = [(start + m.start(), start + m.end()) for m in WORD.finditer(text[start:end])]

    def bare(word):
        return text[word[0] : word[1]].strip(".,:;!?()\"'").lower()

    while words and " ".join(bare(w) for w in words[:2]) in PHRASES:
        words = words[2:]
    while words and bare(words[0]) in FILLER:
        words = words[1:]
    while words and bare(words[-1]) in FILLER:
        words = words[:-1]
    if not words:
        return None
    start, end = words[0][0], words[-1][1]
    while end > start and text[end - 1] in ".,:;!?":
        end -= 1
    if not any(c.isalpha() for c in text[start:end]):
        return None
    if STREET.match(text[start:end]):
        kind = "ADDRESS"
    return start, end, kind


def build_analyzer() -> AnalyzerEngine:
    nlp = NlpEngineProvider(
        nlp_configuration={
            "nlp_engine_name": "spacy",
            "models": [{"lang_code": LANGUAGE, "model_name": MODEL}],
            "ner_model_configuration": {
                "model_to_presidio_entity_mapping": {"PER": "PERSON", "ORG": "ORGANIZATION", "LOC": "LOCATION"},
                "labels_to_ignore": ["MISC"],
            },
        }
    ).create_engine()
    registry = RecognizerRegistry(supported_languages=[LANGUAGE])
    registry.add_recognizer(SpacyRecognizer(supported_language=LANGUAGE, supported_entities=list(TYPES)))
    return AnalyzerEngine(nlp_engine=nlp, registry=registry, supported_languages=[LANGUAGE])


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.analyzer = build_analyzer()  # before the first request is served
    yield


app = FastAPI(title="weir-ner", lifespan=lifespan, docs_url=None, redoc_url=None, openapi_url=None)


@app.exception_handler(RequestValidationError)
async def invalid_request(_: Request, __: RequestValidationError):
    # The default answer repeats the input.
    return JSONResponse({"error": "invalid request"}, status_code=422)


@app.get("/healthz")
def healthz():
    return {"status": "ok"}


@app.post("/analyze")
def analyze(body: AnalyzeRequest, request: Request):
    """Offsets count Unicode code points, not bytes."""
    try:
        found = request.app.state.analyzer.analyze(text=body.text, language=LANGUAGE, entities=list(TYPES))
        entities = []
        for result in sorted(found, key=lambda r: (r.start, r.end)):
            cleaned = clean(body.text, result.start, result.end, TYPES[result.entity_type])
            if cleaned:
                start, end, kind = cleaned
                entities.append({"type": kind, "start": start, "end": end, "score": result.score})
        return {"entities": entities}
    except Exception as err:  # the message of an error can quote the text
        log.error("analyze failed: %s", type(err).__name__)
        return JSONResponse({"error": "analyze failed"}, status_code=500)
