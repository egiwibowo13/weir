# Panduan kerja dengan Claude Code (sekuensial dan paralel)

Folder ini sudah disiapkan dengan agent, skill, dan setting Claude Code supaya implementasi Weir bisa dikerjakan Sonnet, satu per satu atau beberapa task sekaligus.

## Isi konfigurasi

```
CLAUDE.md                         aturan utama, otomatis dibaca setiap sesi
.claude/settings.json             izin perintah (make, go, pnpm, git, docker compose), worktree dari HEAD
.claude/agents/
    task-implementer.md           mengerjakan 1 task backend di worktree sendiri (Sonnet)
    ui-implementer.md             mengerjakan 1 task dashboard di worktree sendiri (Sonnet)
    code-reviewer.md              review baca saja terhadap plan sebelum merge (Sonnet)
.claude/skills/
    wave/       /wave [max] [ID...]   jalankan gelombang task paralel, review, merge, centang
    task/       /task <ID>            kerjakan 1 task di sesi ini (tanpa paralel)
    review/     /review <ID|branch>   review sebuah branch
    progress/   /progress             lihat progress dan task yang siap dikerjakan
    weir-module/                      aturan modul backend (dipakai otomatis oleh agent)
    weir-ui/                          aturan desain dan copy dashboard (dipakai otomatis oleh agent)
.worktreeinclude                  file gitignored yang disalin ke setiap worktree (.env, weir.yaml)
.gitignore
```

## Persiapan sekali saja

0. **Aktifkan konfigurasi Claude Code.** Folder `claude-setup` berisi isi `.claude`. Ubah namanya menjadi `.claude` (Claude tidak diizinkan menulis langsung ke folder `.claude` dari luar). Di PowerShell, dari folder `weir`:
   ```
   Rename-Item claude-setup .claude
   ```
1. **Jadikan folder ini repository git.** Worktree butuh git. Di terminal, dari folder `weir`:
   ```
   git init -b main
   git add .
   git commit -s -m "chore: project docs and Claude Code setup"
   ```
2. **Lingkungan.** Karena proyek ini memakai `make`, Docker (Postgres, Redis, testcontainers), Go, dan pnpm, cara paling lancar di Windows adalah menjalankan Claude Code dari **WSL** dengan repo berada di filesystem WSL (misalnya `~/code/weir`), bukan di `C:\Users\...`. Akses file Windows dari WSL jauh lebih lambat. Docker Desktop dengan integrasi WSL harus aktif.
   Jika tetap di Windows, pastikan Git Bash, `make`, Go, Node + pnpm, dan Docker Desktop terpasang.
3. **Buka sekali dan percayai folder.** Jalankan `claude` di folder repo, terima dialog trust, lalu pilih model Sonnet (`/model`).

## Mode sekuensial (paling aman untuk awal)

```
/task T01
```
Claude membuat branch `task/T01`, mengerjakan, menjalankan `make check`, minta review ke `code-reviewer`, memperbaiki, merge ke `main`, lalu mencentang tracker.

Saran: kerjakan **T01 secara sekuensial** dulu. T01 membuat kerangka semua modul dan wiring bersama, sehingga gelombang berikutnya minim konflik.

## Mode paralel

```
/progress        lihat task yang siap
/wave 3          jalankan sampai 3 task sekaligus
```

Yang terjadi di `/wave`:
1. Orchestrator (sesi utama) memilih task yang dependensinya sudah selesai (plan bagian 12.1).
2. Setiap task dikerjakan subagent di **git worktree terpisah** (`.claude/worktrees/...`), jadi file tidak saling menimpa.
3. Setiap hasil direview oleh `code-reviewer`. Temuan blocking dikembalikan ke implementer (maksimal 2 putaran).
4. Branch yang lolos di-merge satu per satu ke `main`, `make check` dijalankan setiap kali merge, lalu tracker dicentang.
5. Orchestrator melaporkan apa yang sudah merge, apa yang butuh keputusanmu, dan task berikutnya.

Ulangi `/wave` sampai selesai. Kamu bisa memaksa task tertentu: `/wave 2 T16 T17`.

## Tips

- **Mulai dari 3 paralel.** Lebih banyak berarti lebih banyak token dan konflik merge.
- **Izin perintah** sudah diatur di `.claude/settings.json`. Jika muncul prompt izin dari subagent, jawab di sesi utama. Untuk mengurangi prompt, kamu bisa menjalankan sesi utama dalam mode accept edits (Shift+Tab).
- **Keputusan kontrak** (schema, API, config, perilaku privasi) yang tidak ada di plan akan membuat agent berhenti dan bertanya. Jawab, update plan, lalu jalankan `/wave` lagi.
- **Agent teams** (fitur eksperimental Claude Code, `CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1`) tidak diperlukan. Alur `/wave` memakai subagent biasa yang lebih stabil dan lebih hemat token.
- **Jangan push otomatis.** Agent tidak pernah push. Push ke GitHub kamu lakukan sendiri setelah review.
