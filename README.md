# mtk

`mtk` is the command a new machine runs to clone the Montaki repositories and execute the setup those repositories already document.

## Prompt

Paste this to an agent. The report `mtk setup` prints is in English; show it unchanged.

```text
Instale o Montaki e pare se algum comando falhar. Não escolha outro instalador, outra porta nem preencha .env.

macOS ou Linux:
curl -fsSL https://github.com/it-montaki/mtk-cli/releases/latest/download/install.sh | sh
export PATH="$HOME/.mtk/bin:$PATH"
mtk setup

Windows (PowerShell):
irm https://github.com/it-montaki/mtk-cli/releases/latest/download/install.ps1 | iex
mtk setup

Se o comando pedir login, abra o link, digite o código e rode mtk setup de novo.
Se o comando disser que falta o Docker, instale pelo link que ele mostrar e rode mtk setup de novo.
Não clone repositórios, não instale Node e não edite .env por conta própria.
```

The install script cannot change the PATH of the shell that launched it, so the prompt exports `~/.mtk/bin` before `mtk setup`.

## What setup runs

From an empty directory, `mtk setup` does the following and stops at the first failure:

1. Installs Git when it is missing (Linux packages, the macOS command-line-tools dialog, or `winget` on Windows).
2. Installs Node 22.24.0 under `~/.mtk/node` when `node -v` is missing or older than 22.12. The checksum is the published Node SHA-256.
3. Installs GitHub CLI 2.107.0 under `~/.mtk/bin`.
4. Uses an existing `gh` login or an existing SSH key. Otherwise it runs `gh auth login` and exits until that login is finished.
5. Clones `it-montaki/montaki-api`, `montaki-app`, `montaki-web`, and `montaki-backoffice` on `develop`, and `montaki-skills` and `montaki-docs` on `master`. A checkout that is already there keeps its current branch.
6. Runs `npm ci` in `montaki-api`, `npx yarn@1.22.22 install --frozen-lockfile` in the three Yarn repositories, and `npm install` in `montaki-docs`.
7. Copies each `.env.example` to `.env` when `.env` is absent. The two document keys in `montaki-api` are replaced with random 32-byte values, which is what that example says to generate. Firebase, Twilio, and payment values are not invented.
8. Runs `docker compose up -d` in `montaki-api`, waits until `montaki-api-db` is healthy, then `npm run migration:run` and `npm run db:seed`.

Postgres stays on port 5432. The API listens on `PORT` from `.env`, default 3000.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Setup finished and `FIREBASE_CREDENTIALS` is a service-account JSON. Start the API with `npm run start:dev` and check `curl -fsS http://localhost:3000/health`. |
| 2 | Docker is missing. Install it from the link in the report and run `mtk setup` again. |
| 3 | GitHub login is still required. |
| 4 | Clones, dependencies, Postgres, migrations, and seed finished. The API process will not boot until a person pastes `FIREBASE_CREDENTIALS`. |
| 1 | A command failed. The report names it. |

`mtk doctor` only prints what is missing. It installs nothing.

## Develop

```bash
go test ./...
```

A tag `v*` builds the release binaries and `SHA256SUMS`. `install.sh` and `install.ps1` download that release.
