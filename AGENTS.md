# mtk-cli

This repository is the workspace bootstrap command. Product behavior stays in the other Montaki repositories. `mtk setup` runs the scripts those repositories already document.

- Do not invent ports, third-party credentials, or business rules.
- The two document keys are random local values generated when `.env` is created. Example Twilio and invalid Firebase credentials may be pointed at `mtk fake`. Asaas stays on the published sandbox; do not invent its API key. A real service account or a real Twilio token is left untouched.
- English for code, comments, and this file. The pasteable prompt in `README.md` stays in Portuguese.
