# mtk

`mtk` is the command a new machine runs to clone the Montaki repositories and execute the setup those repositories already document.

## Prompt

Paste this to an agent. The report `mtk setup` prints is in English; show it unchanged.

```text
Instale o Montaki e pare se algum comando falhar. Não escolha outro instalador, outra porta nem preencha .env.

macOS ou Linux:
curl -fsSL https://github.com/it-montaki/mtk-cli/releases/latest/download/install.sh | sh
export PATH="$HOME/.mtk/node/bin:$HOME/.mtk/bin:$PATH"
mtk setup

Windows (PowerShell):
irm https://github.com/it-montaki/mtk-cli/releases/latest/download/install.ps1 | iex
$env:Path = "$env:USERPROFILE\.mtk\node;$env:USERPROFILE\.mtk\bin;" + $env:Path
mtk setup

Se o comando pedir login, abra o link, digite o código e rode mtk setup de novo.
Se o comando disser que falta o Docker, instale pelo link que ele mostrar e rode mtk setup de novo.
Se o comando disser que o Docker está em Windows containers, mude para Linux containers e rode mtk setup de novo.
Se mtk setup terminar sem erro, abra outro terminal com o mesmo PATH e deixe rodando: mtk fake up
No diretório montaki-api, deixe rodando: npm run start:dev
Confira com: curl -fsS http://localhost:3000/health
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
7. Copies each `.env.example` to `.env` when `.env` is absent. The two document keys in `montaki-api` are replaced with random 32-byte values, which is what that example says to generate. When the Twilio token is still the example, setup writes `TWILIO_API_BASE_URL=http://127.0.0.1:4010`. When `FIREBASE_CREDENTIALS` is present but is not a service account, setup writes `FIREBASE_AUTH_EMULATOR_HOST=127.0.0.1:9099`. When `PAYMENT_PROVIDER` is still `disabled` and the sandbox fields already satisfy the API schema, setup sets `PAYMENT_PROVIDER=asaas` and leaves the environment on `sandbox`. It does not invent the Asaas key.
8. Runs `docker compose up -d` in `montaki-api`, waits until `montaki-api-db` is healthy, then `npm run migration:run` and `npm run db:seed`. A Docker engine that reports Windows containers stops here: `postgres:16-alpine` is a Linux image, so Docker Desktop has to be on Linux containers.

Postgres stays on port 5432. The API listens on `PORT` from `.env`, default 3000.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Setup finished. Run `mtk fake up` in another terminal, then start the API with `npm run start:dev` and check `curl -fsS http://localhost:3000/health`. |
| 2 | Docker is missing, or it is running Windows containers. Install Docker, or switch Docker Desktop to Linux containers, then run `mtk setup` again. |
| 3 | GitHub login is still required. |
| 4 | Clones, dependencies, Postgres, migrations, and seed finished. The API process will not boot until a person pastes `FIREBASE_CREDENTIALS`. |
| 1 | A command failed. The report names it. |

`mtk doctor` only prints what is missing. It installs nothing.

## Local fakes

`mtk fake` lists the local APIs. `mtk fake up` starts all of them and waits. `mtk fake up twilio` starts one. A new fake is one entry in `internal/fake`.

| Name | Address | What it answers |
| --- | --- | --- |
| twilio | `http://127.0.0.1:4010` | Twilio Verify create and check. The code is `000000`. |
| firebase | `127.0.0.1:9099` | The Firebase Auth admin routes the API calls for project `demo-montaki`. |

Asaas is not faked. Local payments go to `https://api-sandbox.asaas.com`. A person pastes `PAYMENT_PROVIDER_API_KEY` when the example placeholder is still there. Client sign-in in the web and mobile apps, and Storage uploads, still use the Firebase project configured in those apps.

## Develop

```bash
go test ./...
```

A tag `v*` builds the release binaries and `SHA256SUMS`. `install.sh` and `install.ps1` download that release.
