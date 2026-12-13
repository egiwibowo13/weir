import logging

import pytest
from fastapi.testclient import TestClient

from app import MAX_TEXT, app, clean

SECRET = "Budi Santoso rahasia"


@pytest.fixture(scope="module")
def client():
    with TestClient(app) as c:
        yield c


def analyze(client, text, **extra):
    res = client.post("/analyze", json={"text": text, **extra})
    assert res.status_code == 200
    return [(text[e["start"] : e["end"]], e["type"]) for e in res.json()["entities"]]


def test_healthz(client):
    assert client.get("/healthz").json() == {"status": "ok"}


def test_english(client):
    got = analyze(client, "My name is John Smith and I work at Microsoft in London.", language="en")
    assert got == [("John Smith", "PERSON"), ("Microsoft", "ORG"), ("London", "ADDRESS")]


def test_indonesian(client):
    got = analyze(client, "Tolong cek klaim atas nama Dewi Lestari dari RS Siloam Surabaya.")
    assert ("Dewi Lestari", "PERSON") in got
    assert not any(value == "Tolong" for value, _ in got)


@pytest.mark.parametrize("text", ["Halo, saya mau tanya soal tagihan bulan ini.", "Terima kasih, mohon dibantu ya kak."])
def test_greetings_are_not_entities(client, text):
    assert analyze(client, text) == []


def test_offsets_count_code_points(client):
    text = "🙂 é My name is John Smith."
    entity = client.post("/analyze", json={"text": text}).json()["entities"][-1]
    assert (entity["start"], entity["end"]) == (text.index("John"), text.index("John") + len("John Smith"))
    assert entity["score"] >= 0.6


@pytest.mark.parametrize(
    "text,kind,want",
    [
        ("pak agus wijaya minta", "PERSON", ("agus wijaya", "PERSON")),
        ("Jalan Sudirman No", "PERSON", ("Jalan Sudirman", "ADDRESS")),
        ("Jl. Merdeka 5.", "ORG", ("Jl. Merdeka 5", "ADDRESS")),
        ("Terima kasih", "PERSON", None),
        ("Maria Kasih", "PERSON", ("Maria Kasih", "PERSON")),
        ("Selamat Riyadi", "PERSON", ("Selamat Riyadi", "PERSON")),
        ("Selamat", "PERSON", ("Selamat", "PERSON")),
        ("Selamat pagi Budi", "PERSON", ("Budi", "PERSON")),
        ("Halo,", "PERSON", None),
        ("12.", "ADDRESS", None),
    ],
)
def test_clean(text, kind, want):
    got = clean(text, 0, len(text), kind)
    assert (None if got is None else (text[got[0] : got[1]], got[2])) == want


@pytest.mark.parametrize(
    "kwargs",
    [
        {"json": {"text": [SECRET]}},
        {"json": {"txt": SECRET}},
        {"json": {"text": SECRET + "a" * MAX_TEXT}},
        {"content": SECRET, "headers": {"content-type": "application/json"}},
    ],
)
def test_errors_do_not_repeat_the_text(client, kwargs):
    res = client.post("/analyze", **kwargs)
    assert res.status_code == 422
    assert "Budi" not in res.text


def test_failure_does_not_log_the_text(client, caplog, monkeypatch):
    def boom(**_):
        raise ValueError(SECRET)

    monkeypatch.setattr(client.app.state.analyzer, "analyze", boom)
    with caplog.at_level(logging.DEBUG):
        res = client.post("/analyze", json={"text": SECRET})
    assert res.status_code == 500
    assert "Budi" not in res.text + caplog.text
    assert "ValueError" in caplog.text
