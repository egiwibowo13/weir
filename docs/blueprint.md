# Weir: Technical Blueprint

**Weir** · AI Gateway for privacy and data governance. *Weir (pronounced "weer")*

> Status: **FINAL v1.3** (13 Desember 2026: tambah 4.3 tokenisasi, ruang lingkup MVP diperbarui di bagian 8 dan 11; v1.3: NER via HTTP, policy sebagai data, Redis wajib, kode modular. Keputusan teknis Q18 sampai Q27 ada di implementation plan). Semua keputusan Q1 sampai Q16 dan nama sudah dikunci. Desain UI selesai. Schema database dan kontrak API ada di implementation plan. Langkah berikutnya: implementasi sesuai `docs/implementation-plan.md`.
> Di dokumen ini, "Gateway" merujuk ke Weir. CLI: `weir` (`weir serve`, `weir serve --mode=privacy`, `weir verify-audit`).

---

## 0. Ringkasan

**Positioning (tetap seperti usulanmu):**

> **AI Privacy & Data Governance Gateway**
> The security layer between your data and every AI model.

Empat janji inti:

1. **Control what enters AI**: deteksi, klasifikasi, masking/tokenisasi data sebelum sampai ke model.
2. **Control where it's processed**: routing berdasarkan sensitivitas data dan lokasi/kebijakan retensi provider.
3. **Control what leaves**: scan output model dan blokir kebocoran.
4. **Prove it**: audit trail yang bisa dibuktikan tidak diubah, plus laporan yang dipetakan ke regulasi.

Keputusan arsitektur yang diusulkan (setuju dengan rekomendasimu, dengan beberapa catatan di bagian 5):

| Keputusan | Pilihan |
|---|---|
| A. Arsitektur gateway | **Modular Monolith** (Go, satu binary) |
| B. Privacy Engine | **Embedded + Standalone** (binary yang sama, mode berbeda) |
| C. API | **OpenAI-compatible** sebagai standar utama, Anthropic Messages API sebagai P1 |

---

## 1. Temuan riset: pasar "PII masking proxy" sudah ramai

Ini temuan paling penting untuk strategi. Fitur "masking PII sebelum ke LLM" **bukan lagi diferensiasi**:

| Pemain | Catatan |
|---|---|
| LiteLLM | Guardrail Presidio built-in, butuh deploy Presidio Analyzer + Anonymizer terpisah |
| Bifrost (Maxim AI) | Open source, **ditulis dengan Go**, redaksi PII sebagai policy di gateway. Kompetitor paling mirip secara teknis |
| Kong AI Gateway | PII anonymizer service terpisah, fitur enterprise |
| Portkey | Redaksi PII, tidak reversible |
| PrivAiTe, VeilLLM, AI Security Gateway, Grepture | Proxy open source yang fokus ke redaksi PII (sebagian reversible) |

**Kesimpulan:** kalau kita hanya "gateway + PII masking", kita jadi proyek ke sekian. Diferensiasi harus ada di **governance & proof**, bukan di deteksi saja.

### Usulan diferensiator (yang belum dikerjakan serius oleh pemain di atas)

| # | Diferensiator | Kenapa penting |
|---|---|---|
| D1 | **Sovereignty routing**: data Restricted otomatis diarahkan ke model lokal (Ollama/vLLM), bukan cuma di-mask | Memenuhi pilar "Control where data is processed" secara nyata |
| D2 | **Provider Data Posture Registry**: setiap provider/model punya atribut retensi, ZDR, region, training use. Policy bisa memakai atribut ini | Contoh: "data Confidential hanya boleh ke provider dengan ZDR aktif" |
| D3 | **Tamper evident audit** (hash chain) + **compliance evidence export** | Pilar "Prove". Regulasi baru menuntut organisasi bisa *membuktikan* kepatuhan, bukan sekadar menyatakan |
| D4 | **Indonesia first detector pack**: NIK, NPWP, No. KK, BPJS, nomor HP +62, rekening bank lokal, plat nomor, alamat Indonesia | Hampir semua tool di atas berbasis Presidio yang lemah untuk format Indonesia |
| D5 | **Compliance mapping UU PDP + PP 33/2026**, lalu GDPR | PP 33/2026 berlaku efektif **16 Januari 2027**. Timing pas |
| D6 | **Policy simulator + Monitor mode** (shadow) | Tim bisa uji policy di traffic nyata tanpa memblokir apa pun |

**Positioning (DIPUTUSKAN, Q1):** produk **global**. README, docs, dan UI dalam bahasa Inggris. Indonesia detector pack dan UU PDP mapping tetap ada sebagai salah satu compliance pack, bukan identitas utama produk.

---

## 2. Target pengguna (ICP)

| Persona | Kebutuhan utama | Fitur kunci |
|---|---|---|
| Platform / DevOps engineer | Satu endpoint untuk semua model, mudah dipasang | OpenAI-compatible API, Docker Compose, model alias |
| Security / CISO | Data sensitif tidak keluar tanpa kontrol | Policy engine, DLP input/output, Strict mode |
| DPO / Compliance | Bukti kepatuhan, catatan pemrosesan | Audit trail, laporan, mapping regulasi |
| Engineering manager / Finance | Biaya terkendali | Usage, cost, budget |

Segmen awal yang realistis: perusahaan menengah di Indonesia (fintech, kesehatan, BUMN/pemerintah, ITSM vendor) yang mulai memakai LLM dan terkena UU PDP.

---

## 3. Konsep domain

```
Organization
 └── Project
      ├── Application ──── API Key (banyak)
      ├── Policy Set (versioned)
      └── Budget
Provider ── Model ── Data Posture (retensi, ZDR, region, training use)
Model Alias / Route ── target model + fallback
Data Class: Public < Internal < Confidential < Restricted
Detector ── menghasilkan Detection ── dipetakan ke Data Class
Request Record (metadata saja) ── Policy Decision ── Audit Event (hash chain)
```

### 3.1 Data Classification (default, bisa diubah)

| Level | Contoh default | Perlakuan default (Balanced) |
|---|---|---|
| Public | Tidak ada temuan | Allow |
| Internal | Email kantor, nama perusahaan, istilah internal (custom dictionary) | Allow + log |
| Confidential | NIK, NPWP, nomor HP, email pribadi, rekening, alamat, API key/secret | Tokenize sebelum ke cloud |
| Restricted | Data pribadi spesifik menurut UU PDP: kesehatan, biometrik, genetika, catatan kejahatan, data anak, keuangan pribadi. Juga kombinasi identitas (nama + NIK + alamat) | Route ke model lokal, atau Block jika tidak ada model lokal |

Klasifikasi request = **level tertinggi** dari semua detection, ditambah label yang dikirim aplikasi lewat header (`X-Data-Class`), mana yang lebih tinggi.

### 3.2 Aksi privacy

| Aksi | Arti | Reversible |
|---|---|---|
| `allow` | Teruskan apa adanya | |
| `mask` | Ganti dengan `[EMAIL]`, tidak bisa dikembalikan | Tidak |
| `tokenize` | Ganti dengan token deterministik `<<PERSON_7f3a>>`, dikembalikan di response | Ya |
| `route` | Alihkan ke model/provider lain (biasanya lokal) | |
| `block` | Tolak dengan error terstruktur | |

Prioritas saat beberapa policy cocok: `block` > `route` > `tokenize` > `mask` > `allow`.

---

## 4. Alur request (pipeline)

```
Client (OpenAI SDK)
   │  POST /v1/chat/completions
   ▼
[1] AuthN API key ─► [2] Rate limit & budget ─► [3] Parse & normalize payload
   ▼
[4] Privacy scan INPUT  (detectors: regex+checksum, dictionary, secret, NER opsional)
   ▼
[5] Classify (Data Class)
   ▼
[6] Policy evaluation (OPA embedded) ── input: app, user, data class, detections,
   │                                     model, provider posture, mode
   ▼
[7] Transform (mask / tokenize) atau Route atau Block
   ▼
[8] Forward ke provider (retry, timeout, fallback, health aware)
   ▼
[9] Privacy scan OUTPUT (streaming aware) + detokenize
   ▼
[10] Audit event (metadata, hash chain) + metrics + usage
   ▼
Response ke client
```

### 4.1 Hal teknis yang sulit (perlu diputuskan sejak awal)

1. **Streaming + detokenize**: token `<<PERSON_7f3a>>` bisa terpotong di dua chunk SSE. Solusi: buffer kecil (sliding window) yang menahan output sampai pola token lengkap. Menambah latensi kecil.
2. **Streaming + output DLP**: scan per window. Jika output mengandung data Restricted di tengah stream, kita tidak bisa "menarik" chunk yang sudah terkirim. Pilihan: Strict mode menahan buffer lebih besar, Balanced mode mask di tempat.
3. **Multi turn conversation**: client mengirim ulang riwayat yang sudah didetokenize. Dengan **tokenisasi deterministik** (HMAC per application), nilai yang sama selalu jadi token yang sama, jadi konteks percakapan tetap konsisten tanpa vault persisten.
4. **Tool calls & multimodal**: argumen tool call juga harus discan. Gambar/file: v0.1 cukup policy "block atau allow", OCR nanti.
5. **Fail mode**: jika detector error/timeout, request diteruskan atau ditolak? (Q6)

### 4.2 Mode operasi

| Mode | Perilaku |
|---|---|
| **Monitor** | Deteksi + log saja, tidak mengubah request. Untuk rollout awal (usulan tambahan) |
| **Balanced** | Tokenize Confidential, route/block Restricted. Detector error: fail open + alert, **kecuali** aplikasi ditandai sensitif |
| **Strict** | Semua Confidential+ hanya ke provider dengan posture "ZDR/no training", output scan wajib dengan buffer penuh, detector error: **fail closed**, request tanpa klasifikasi jelas diperlakukan sebagai Confidential |

Mode diset per **Application** (bukan global), dengan default dari Project.

### 4.3 Reversible tokenization: mekanisme

Tujuan: model cloud tidak pernah melihat nilai asli, tapi jawaban ke aplikasi tetap lengkap.

**Alur per request**
1. Deteksi span sensitif (pola, checksum, dictionary, NER).
2. Normalisasi nilai sebelum di hash (contoh: `0812 3456 7890` dan `+62 812 3456 7890` jadi satu bentuk).
3. Buat token deterministik: `<<TIPE_hash>>`, dengan `hash = HMAC_SHA256(secret_aplikasi, tipe + nilai_normal)` dipotong 8 karakter hex atau lebih.
4. Simpan mapping `token → nilai asli` **di memori, hanya selama request berjalan**. Tidak pernah ditulis ke disk atau log.
5. Kirim teks bertoken ke model.
6. Detokenisasi jawaban (termasuk streaming dan argumen tool call), lalu buang mapping.
7. Audit hanya mencatat tipe dan jumlah deteksi.

**Keputusan desain**
| Hal | Keputusan |
|---|---|
| Format token di jalur kirim | `<<PERSON_7f3a91c2>>` (pembatas wajib). UI boleh menampilkan bentuk ringkas |
| Panjang hash | Minimal 8 hex. Cek bentrokan di dalam satu request, perpanjang jika bentrok |
| Secret | Per aplikasi, disimpan terenkripsi. Mode Strict: rotasi per percakapan atau per hari (opsional) supaya request tidak bisa dihubungkan |
| Multi turn | Konsisten otomatis karena deterministik, tanpa vault persisten |
| Streaming | Buffer kecil sampai pola token lengkap sebelum diganti |
| Model mengubah token | Pencocokan toleran (huruf besar kecil, pembatas hilang). Gagal restore dicatat sebagai warning di audit |
| Token tak dikenal di output | Dibiarkan, dicatat sebagai warning |
| Mask permanen | Aksi terpisah (`mask`): diganti `[EMAIL]`, tanpa mapping |

**Trade off yang diterima:** karena deterministik, provider bisa melihat token yang sama muncul berulang (linkability), walau tidak tahu nilainya. Mitigasi: rotasi secret di mode Strict.

---

## 5. Keputusan arsitektur (A, B, C) dan catatan

### A. Modular Monolith: setuju

Alasan: open source harus mudah dipasang (`docker compose up`), satu binary mudah di audit, latensi rendah (tidak ada hop jaringan antar service). Modul dipisah ketat lewat interface Go supaya bisa dipecah nanti.

Catatan: jalankan **stateless** sejak awal (state di Postgres/Redis) supaya bisa horizontal scale tanpa refactor.

### B. Privacy Engine Embedded + Standalone: setuju

Implementasi: satu package Go `privacy`, dipakai dengan tiga cara:

| Cara | Untuk siapa |
|---|---|
| Embedded di gateway | Default |
| `gateway serve --mode=privacy` → HTTP API `/privacy/v1/scan`, `/transform`, `/restore` | Tim yang sudah pakai LiteLLM/Kong tapi mau privacy engine kita |
| Go library `pkg/privacy` | Developer Go yang mau embed langsung |

Mode standalone juga strategi adopsi: kita bisa jadi **guardrail plugin untuk LiteLLM**, jadi tidak harus mengganti gateway mereka.

### C. OpenAI-compatible: setuju, dengan tambahan

| Endpoint | Prioritas |
|---|---|
| `POST /v1/chat/completions` (stream & non stream) | P0 |
| `POST /v1/embeddings` | P0 (sering dipakai RAG, sering berisi data sensitif) |
| `GET /v1/models` | P0 |
| `POST /v1/messages` (Anthropic native, untuk Claude Code & SDK Anthropic) | P1 |
| `POST /v1/responses` (OpenAI Responses API) | P1 |

Tidak membuat custom unified API dulu. Ekstensi via header `X-Gateway-*` dan field `metadata`.

### D. Catatan tambahan untuk tech stack

| Komponen | Usulan | Catatan |
|---|---|---|
| Gateway Core | Go | Setuju |
| Policy Engine | **OPA sebagai Go library (embedded)**, bukan sidecar | Rego sulit untuk user awam. **YAML policy DSL** disimpan sebagai data dan dievaluasi oleh satu modul Rego tetap, Rego mentah tersedia sebagai mode advanced (Q4, Q21) |
| Database | PostgreSQL | Setuju. Audit table partitioned by month |
| Cache / rate limit | **Redis (wajib sejak MVP)** untuk rate limit, counter budget, dan pub/sub antar instance | Postgres tetap sumber kebenaran. Detail di implementation plan 8.7 |
| PII Detection | Go native: regex + checksum/validator + dictionary + secret scanner | Deteksi terstruktur, cepat, deterministik |
| NER (nama orang, organisasi, alamat bebas) | **Wajib di v0.1 (Q9).** Usulan: container terpisah `ner` (Python, Presidio + model NER multibahasa), dipanggil gateway via HTTP JSON (Q20), sudah termasuk di Docker Compose dan aktif secara default | Core gateway tetap satu binary Go. Jika container NER mati, gateway turun ke detector deterministik dan mengikuti fail mode (Q6). Akurasi NER bahasa Indonesia perlu dibenchmark sejak awal (lihat Q16) |
| Local LLM | Ollama / vLLM | Diperlakukan sebagai provider biasa dengan posture `local` |
| Cloud LLM | OpenAI, Anthropic, Gemini | + OpenAI-compatible generic (Groq, OpenRouter, Azure, dll.) |
| Dashboard | React + TypeScript | Disajikan dari binary yang sama (embed static) |
| Observability | OpenTelemetry + Prometheus | Setuju. **Jangan** pernah menaruh isi prompt di span/log |
| Deployment | Docker Compose | + Helm chart di P1 |
| Config | **Hybrid**: file YAML (GitOps) + dashboard. File jadi sumber kebenaran jika ada (Q5) | |

---

## 6. Audit trail (pilar "Prove")

Prinsip: **metadata only by default**. Isi prompt/response tidak disimpan.

Field per event:

```
event_id, timestamp, org_id, project_id, app_id, api_key_id,
end_user_hash (dari header X-End-User, di-hash),
requested_model, routed_model, provider, provider_region,
data_class, detections: [{type: "ID_NIK", count: 2}],   // tanpa nilai
policy_set_version, matched_policies, action, mode,
tokens_in, tokens_out, est_cost, latency_ms, status,
prev_hash, hash   // SHA-256 chain
```

- **Hash chain** per project: setiap event menyimpan hash event sebelumnya. Endpoint `verify` untuk membuktikan log tidak diubah.
- **Opsional** (P2): payload capture terenkripsi dengan retensi pendek, untuk investigasi, mati secara default.
- **Export**: CSV/JSON + laporan ringkas "Record of AI Processing" yang bisa dipakai sebagai bahan ROPA (catatan aktivitas pemrosesan) untuk DPO.

---

## 7. Rancangan API (sketsa, detail di fase berikutnya)

**Gateway (data plane)**
```
POST /v1/chat/completions
POST /v1/embeddings
GET  /v1/models
```

**Privacy standalone**
```
POST /privacy/v1/scan        → detections + data class
POST /privacy/v1/transform   → payload yang sudah di mask/tokenize
POST /privacy/v1/restore     → detokenize
```

**Admin (control plane)**
```
/admin/v1/projects
/admin/v1/applications
/admin/v1/applications/{id}/keys
/admin/v1/providers
/admin/v1/models
/admin/v1/routes                 (model alias + fallback)
/admin/v1/policies
/admin/v1/policies/{id}/simulate (uji policy dengan contoh teks)
/admin/v1/detectors
/admin/v1/audit/events
/admin/v1/audit/verify
/admin/v1/usage
/admin/v1/budgets
```

**Operations**
```
GET /healthz   GET /readyz   GET /metrics
```

### Contoh policy (YAML DSL usulan)

```yaml
policy_set: default
version: 3
policies:
  - name: restricted-stays-local
    when:
      data_class: [restricted]
    then:
      action: route
      target: local/llama-3.3-70b

  - name: confidential-only-to-zdr
    when:
      data_class: [confidential]
      provider.posture.zero_retention: false
    then:
      action: tokenize

  - name: block-secrets
    when:
      detection: [SECRET_API_KEY, PRIVATE_KEY]
    then:
      action: block
      message: "Request contains credentials"
```

---

## 8. Ruang lingkup MVP dan prioritas kerja

**Keputusan (Q17):** semua fitur di bawah masuk **MVP**. Prioritas hanya menentukan **urutan pengerjaan**, bukan apakah fitur ikut rilis. P0 dikerjakan dulu, P1 setelahnya, dan MVP baru dirilis saat P0 dan P1 selesai. Gemini dikerjakan **setelah MVP**.

| Kategori | Fitur | Prioritas kerja | Halaman UI |
|---|---|---|---|
| Gateway | OpenAI-compatible API (`/v1/chat/completions`, `/v1/embeddings`, `/v1/models`) | P0 | Tidak ada (contoh kode di Setup, Create key) |
| Gateway | Multi-provider routing: OpenAI, Anthropic, Ollama | P0 | Providers and Models |
| Gateway | Streaming response, termasuk detokenisasi streaming | P0 | Tidak ada |
| Gateway | Model alias (route) | P0 | Routes, New route |
| Gateway | Timeout & retry | P0 | Routes, New route |
| Gateway | Provider health check | P0 | Overview, Providers |
| Gateway | Fallback route (memakai health check) | P1 | Routes |
| Security | Authentication admin & API key management (hash, tampil sekali, revoke) | P0 | Sign in, Admins, Create key, Revoke key |
| Security | Application management | P0 | Applications, New dan Edit application |
| Security | Privacy policy engine (YAML DSL + OPA) | P0 | Policies, Add rule |
| Security | PII detection: pack Global, Indonesia, Secrets | P0 | Detectors |
| Security | NER (container `ner`) | P0 | Detectors, Settings |
| Security | Data classification (4 level) | P0 | Detectors |
| Security | Data masking & reversible tokenization (bagian 4.3) | P0 | Policies (simulator) |
| Security | Mode Monitor, Balanced, Strict | P0 | Applications |
| Security | Sovereignty routing ke model lokal | P0 | Routes, Policies |
| Security | Metadata audit trail | P0 | Activity, Event detail |
| Security | Hash chain + verify | P1 | Activity, Event detail |
| Security | Output scanning (response DLP) | P1 | Activity (keputusan output) |
| Security | Custom pattern | P1 | Detectors |
| Governance | Rate limiting (per app dan per key) | P0 | New dan Edit application, Create key |
| Governance | Token usage tracking | P0 | Usage |
| Governance | Cost estimation (harga diisi user) | P1 | Overview, Usage |
| Governance | Budget management (alert, blokir, reset bulanan) | P1 | Usage, Set budget |
| Governance | Provider data posture registry | P1 | Providers, Connect provider |
| Administration | Basic dashboard | P0 | Semua halaman |
| Administration | Configuration management (`weir.yaml` menang) | P0 | Settings |
| Administration | Setup pertama kali & empty state | P0 | Setup, Overview kosong |
| Administration | Policy simulator | P1 | Policies |
| Administration | Policy versioning, publish, rollback | P1 | Publish policy, Version history |
| Operations | Health & readiness API | P0 | Tidak ada |
| Operations | Metrics (Prometheus) & tracing (OpenTelemetry) | P0 | Tidak ada (overhead tampil di Overview) |
| Documentation | Installation & API documentation + benchmark detector | P0 | Tidak ada |

### Setelah MVP

| Fitur | Catatan |
|---|---|
| Provider Gemini | Keputusan Egi (Q17) |
| Provider vLLM | Asumsi ikut setelah MVP bersama Gemini, karena Ollama sudah menutup kebutuhan model lokal. Bisa dinaikkan kalau perlu |
| Anthropic Messages API (`/v1/messages`) dan OpenAI Responses API | Endpoint tambahan |
| Compliance report UU PDP / PP 33 | Tombol "Processing report" di Activity disembunyikan di MVP |
| NER khusus bahasa Indonesia | Q16 |
| Helm chart | Docker Compose dulu |
| SSO, RBAC, payload capture terenkripsi | Kandidat fitur enterprise (open core) |

## 9. Struktur repository

Kode dipecah **modular per domain** (identity, apps, catalog, privacy, policy, audit, usage, settings, reporting), dengan kode bersama di `internal/platform` dan orkestrator pipeline di `internal/gateway`. Struktur lengkap, isi standar satu modul, aturan antar modul, dan kepemilikan tabel ada di `docs/implementation-plan.md` bagian 4.

Detector pack berbentuk **data (YAML)** supaya kontributor dari negara lain bisa menambah pack tanpa menulis Go.

---

## 10. Target non fungsional (usulan, perlu konfirmasi)

| Metrik | Target v0.1 |
|---|---|
| Overhead latensi gateway (tanpa NER), prompt 8k token | p95 < 20 ms |
| Throughput single node (4 vCPU) | ≥ 500 RPS non streaming |
| Recall detector terstruktur (NIK, NPWP, email, HP, kartu) | ≥ 98% di dataset sintetis |
| Prompt/response tersimpan secara default | **Nol** |
| Waktu dari clone sampai request pertama | < 5 menit |

---

## 11. Roadmap

| Milestone | Isi | Prioritas |
|---|---|---|
| M0 Fondasi | Repo, CI, config loader, migration Postgres, auth admin, API key | P0 |
| M1 Gateway core | Chat, embeddings, models, streaming, alias, timeout & retry, health check, 3 provider | P0 |
| M2 Privacy engine | Detector pack, NER container, klasifikasi, mask & tokenisasi, mode standalone | P0 |
| M3 Policy & audit | YAML DSL + OPA, 3 mode, routing lokal, audit metadata, rate limit, usage | P0 |
| M4 Dashboard inti | Semua halaman P0, Setup, empty state | P0 |
| M5 Lengkapi MVP | Fallback, hash chain, output DLP, custom pattern, cost, budget, posture registry, simulator, policy versioning, docs dan benchmark | P1 |
| **Rilis MVP** | Setelah M0 sampai M5 selesai | |
| Setelah MVP | Gemini, vLLM, endpoint tambahan, compliance report, Helm, fitur enterprise | |

## 12. Referensi standar (diperbarui)

- **OWASP GenAI LLM Top 10 2026** (rilis Agustus 2026, menggantikan versi 2025): https://genai.owasp.org/resource/owasp-genai-llm-top-10-2026/ . Fokus kita: Prompt Injection dan Sensitive Information Disclosure (dua teratas), plus output handling.
- **NIST AI 600-1** (AI RMF Generative AI Profile): https://www.nist.gov/publications/artificial-intelligence-risk-management-framework-generative-artificial-intelligence
- **UU 27/2022 (UU PDP)** dan **PP 33/2026** tentang pelaksanaan UU PDP, berlaku efektif 16 Januari 2027. Relevan: transfer data lintas negara, ROPA, DPIA, pembuktian kepatuhan.
- **OpenAI API data controls**: https://developers.openai.com/api/docs/guides/your-data
- **Anthropic API data retention / ZDR**: https://platform.claude.com/docs/en/manage-claude/api-and-data-retention
- Catatan: nilai di Provider Data Posture Registry **diisi dari dokumen resmi provider dan diberi tanggal verifikasi**, karena kebijakan ini sering berubah. Jangan di hardcode tanpa sumber.

Dokumen kepatuhan yang dihasilkan produk adalah **bahan pendukung**, bukan jaminan kepatuhan hukum. Perlu disclaimer di docs.

---

## 13. Ruang lingkup desain UI (dikerjakan setelah blueprint final)

Semua halaman di bawah akan didesain sekarang. Yang dibangun di v0.1 ditentukan oleh Q15. Copy UI dalam bahasa Inggris: profesional, singkat, mudah dipahami, tanpa tanda hubung.

1. **Overview**: total request, request yang dilindungi, data yang ditahan, biaya, provider status
2. **Applications**: daftar aplikasi, mode privasi, API key
3. **Providers & Models**: koneksi provider, posture data, status kesehatan
4. **Routes**: alias model dan fallback
5. **Policies**: editor YAML + editor visual + **simulator**
6. **Detectors**: pack aktif, custom pattern, dictionary
7. **Activity**: log audit, filter per aplikasi / kelas data / aksi, verifikasi integritas log
8. **Usage & Cost**: token, biaya, budget
9. **Settings**: organisasi, mode default, retensi log

---

## 14. Keputusan yang sudah dikunci

| # | Topik | Keputusan |
|---|---|---|
| Q1 | Positioning | **Global**. Indonesia sebagai salah satu compliance pack |
| Q2 | Lisensi & bisnis | **Open core**, core **Apache 2.0**. Proyek berdiri sendiri, **tidak** di bawah Lentera Bisnis |
| Q3 | Fitur tambahan bagian 8 | **Diterima semua** |
| Q4 | Bahasa policy | **YAML DSL** disimpan sebagai data, dievaluasi satu modul Rego tetap (Q21). Rego mentah sebagai mode advanced |
| Q5 | Konfigurasi | **Hybrid**, file YAML menang jika ada |
| Q6 | Fail mode | Balanced: fail open + alert. Strict: fail closed |
| Q7 | Dashboard | **Ada di v0.1** |
| Q8 | Provider MVP | OpenAI, Anthropic, Ollama. Gemini dan vLLM setelah MVP |
| Q9 | NER | **Wajib di v0.1** (container `ner`, lihat bagian 5D) |
| Q10 | Nama | **Weir** (deskriptor: "Weir AI Gateway") |
| Q11 | Bahasa | README/docs/UI bahasa Inggris, docs bahasa Indonesia sebagai tambahan |
| Q12 | Target non fungsional | Dijelaskan di chat. **Angka di bagian 10 dipakai sebagai target awal** kecuali ada keberatan, bisa direvisi setelah benchmark pertama |
| Q17 | Ruang lingkup MVP | Semua fitur di daftar awal Egi dan semua layar yang sudah didesain masuk MVP. P0 dan P1 hanya urutan kerja. Gemini setelah MVP |
| Q13 | Tenancy | Single org dengan banyak Project, model data siap multi org |

---

## 15. Kandidat nama (Q10)

Arahan (revisi): nama harus **terdengar profesional dan global**, tidak harus bernuansa Indonesia.

### Nama yang dicoret karena sudah dipakai di ruang yang sama

| Nama | Sudah dipakai oleh |
|---|---|
| Wardline | Static analyzer security Python (PyPI) |
| Cordon | Control layer untuk AI agent (`cordon-ai`) |
| Parapet | Proxy firewall LLM open source |
| Bulwark | LLM security gateway enterprise + package npm `@bulwark-ai/gateway` |
| Portcullis | Paper AAAI 2025 berjudul "privacy gateway for LLM inference" |
| Attesta | Layanan AI governance |
| Custodia | Perangkat AI lokal untuk data sensitif |
| Privora | Private AI infrastructure |

Pelajaran: kata keamanan bahasa Inggris yang umum (ward, guard, bulwark, sentinel, shield) hampir semuanya sudah dipakai produk AI security. Nama yang lebih aman adalah kata yang **elegan tapi tidak klise**.

### Putaran 2: dicoret

| Nama | Alasan |
|---|---|
| Oriel | Terlalu banyak dipakai (masukan Egi) |
| Lethe | Dipakai Ethyca (privacy automation) dan tool redaksi repo sebelum ke LLM |
| Velum | Terlalu mirip Vellum, platform LLM yang juga berfungsi sebagai proxy |
| Sluice | Sudah ada "Sluis", gateway privasi OpenAI-compatible |

### Shortlist baru (lolos pengecekan awal)

| Nama | Arti / cerita | CLI | Catatan |
|---|---|---|---|
| **Weir** ⭐ | Bendung: bangunan rendah di sungai yang membiarkan air tetap mengalir tapi mengatur debit dan levelnya. Data tetap mengalir ke AI, tapi terkendali | `weir serve` | 4 huruf, profesional, metafora "kontrol aliran" pas untuk gateway. Juga nama keluarga umum, jadi perlu kata pendamping di SEO (misal "Weir AI Gateway") |
| **Sepal** | Kelopak luar yang melindungi kuncup bunga sebelum mekar | `sepal serve` | Unik dan elegan. Gravitee pernah memakai kata ini sebagai metafora di artikel, tapi bukan nama produk |
| **Scrim** | Kain panggung yang menyembunyikan atau memperlihatkan isi di belakangnya | `scrim serve` | Satu produk presentasi kecil memakai nama ini, beda kategori |

**DIPUTUSKAN: Weir.** Nama produk satu kata, "AI Gateway" hanya sebagai deskriptor.

| Pemakaian | Bentuk |
|---|---|
| Nama produk | Weir |
| Tagline / SEO | Weir AI Gateway · "The privacy gateway for AI" |
| CLI & binary | `weir` |
| GitHub org (usulan) | `weirhq` atau `weir-ai` |
| Docker image / Go module | mengikuti org, mis. `weirhq/weir` |
| README | sertakan panduan ucapan: Weir (pronounced "weer") |

To do sebelum publik: amankan GitHub org, domain, Docker Hub, Go module path, cek merek dagang.

Pengecekan hanya lewat pencarian web. Sebelum dikunci: GitHub org, domain, Docker Hub, Go module path, merek dagang.

---

## 16. Pertanyaan lanjutan

**Status: Q14 sampai Q16 DIPUTUSKAN mengikuti usulan** (NER container terpisah, 7 halaman inti dashboard di v0.1, NER multibahasa dulu dan model Indonesia di v0.2).

| # | Pertanyaan | Keputusan |
|---|---|---|
| Q14 | NER sebagai container Python terpisah (Presidio + model multibahasa) yang ikut di Docker Compose. Setuju, atau harus tetap satu binary Go (model ONNX di dalam Go, image jauh lebih besar dan build lebih rumit)? | Container terpisah |
| Q15 | Halaman dashboard yang **wajib** di v0.1: Overview, Applications, Providers & Models, Routes, Policies (editor + simulator), Activity, Settings. Usage & Cost versi sederhana, Detectors read only. Setuju? | Ya |
| Q16 | NER bahasa Indonesia: v0.1 cukup model multibahasa dengan benchmark yang dipublikasikan apa adanya, atau perlu model khusus Indonesia (lebih akurat, tapi menambah waktu)? | Multibahasa dulu, model Indonesia di v0.2 |

Setelah nama dipilih dan Q14 sampai Q16 terjawab:
1. Blueprint v1.0
2. **Desain UI** (halaman di bagian 13)
3. Database schema + OpenAPI spec
4. Implementasi M0
