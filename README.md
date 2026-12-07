# Go Adventures

Are you ready for an RPG adventure feeling like eSports?

## Concept

Go Adventures is a web platform for asynchronous RPG games played via the browser on desktop and mobile devices. Game Master (GM) can create a campaign draft in their dashboard:

- Game system (D&D, Daggerheart, Mörk BORG and other -BORG systems)
- Story context
- Desired story arc (what the Playable Characters (PCs) will achieve throughout the story)
- Level of assistance
- Monster compendium
- Non Playable Characters (NPCs)
- Encounters
- Chronologic events timeline for real time play

These informations are used then by the platform's LLM to assist the GM in creating a fast paced, almost real time game session where monsters, NPCs, and events happen on their own with or without the PCs interaction (but it is assumed PCs will want to do that). It doesn't have to be a single file, it can be split into multiple reusable Markdown documents.

The platform should visually show the dice rolls, and log everything as the game progresses. Each player (GM and PCs) should have their own unique view showing the game from their unique perspective. There should be also a "spectator view" showing the game progress as a read-only story recap playing out in real time.

## Game loop

GM creates the draft of the campaign ahead of the play session. When the game session ends, GM is introducing each PC, they add their own flavor text and a single output is shown.

Each round is GM presenting the situation and PCs adding their actions, then GM is deciding what is happening with the support of the LLM powering the platform.

Statistics are automatically calculated, rolls done, everything updated without the hassle of the GM or PCs, with some exceptions like special overrides by the GM giving items, doing extra damage, or intervening.

Monster compendium, Encounters, and Events contain triggers and frequency of actions taken independently like monsters attacking every X-round, or each Y-minute, enemies appearing at frequent intervals etc.

## LLM assist

GM should have an option to use built-in local LLM (ollama qwen2.5:1.5b) to get a suggestion based on the story so far or processing the input from the PCs.

GM can take the input as-is, edit it and use it modified, or can completely ignore it. The platform should support all three options.

## Platform data model considerations

There should be accounts and session management for all players (GM and PCs), storage and export for the campaign draft (Markdown files), campaign draft template to fill out somewhere outside of the system and upload it, and views for every user of the platform (GM, PCs, spectator). Spectator view does not require a password or account, but it might be disabled by the GM. GM can create multiple campaigns, each one is unique.

Each roll, decision, and trigger should have an object in the database to be auditable and reproducible.

At the end of the session, the outpout should be a ready-to-read story of the adventure that can be shared as something to read.

Use Go-Lang, make the Kamal-like deployment script that will work on Hetzner CX23-like instance, it should require absolutely minimal technical knowledge to be launched.

Please refactor the app into the /app folder and make sure it's very readable and uses clear method names etc., comes with internal documentation in the comments and passes linter: golangci-lint

## UX considerations

The platform should work on a desktop and mobile devices (with HTML notifications for new events), in an asynchronous way using go channels. Make it responsive, clean to use but use a theme that feels adventure-like.

## Run locally

Install Go 1.25 or newer. From this directory, run:

```sh
go run ./app
```

Open [localhost:8080](http://localhost:8080) and create an account. Create a campaign, share the invite link with your players, and open the first round when you’re ready. Accounts can run their own campaigns and join other campaigns as players.

For suggestions, install and start Ollama on the same machine, then run `ollama pull qwen2.5:1.5b`. The GM can request a suggestion during a live session and publish it as written, edit it before publishing, or discard it. The game loop works with Ollama offline. Set `OLLAMA_URL` or `OLLAMA_MODEL` to change the defaults. [Ollama model page](https://ollama.com/library/qwen2.5:1.5b)

## Prepare and play a campaign

- Download **Get template** from the campaign draft. Fill it out in the browser or work in one or more Markdown files. Uploading files replaces the saved draft and combines the files in the selected order. Export the combined draft at any time.
- Use the `triggers` blocks to schedule events. Write one JSON array per block and give each event a `name`, optional `text`, and exactly one of `every_rounds` or `every_seconds`. Round intervals count from round 1, so an interval of 2 fires in rounds 2, 4, and so on. Time intervals run from the session start, with a minimum interval of 5 seconds. Add `damage` and an exact character `target` to subtract HP. The audit records each scheduled time and actual execution, including catch-up after a restart.
- The GM and player can submit their portions of a character introduction separately. The log publishes the combined introduction once both arrive. At the end of the adventure, it publishes any remaining partial introductions.
- Players submit actions and can roll directly. The GM can post scenes, resolve actions with optional dice or HP changes, adjust character sheets, and grant items. Dice totals use the recorded individual results and modifier. The game system guides the GM and Ollama. Mechanics use configurable dice, HP, and modifiers across systems.
- The optional spectator link works without an account. It shows public narration, introductions, resolutions, triggers, and public dice rolls. Browser notifications require HTTPS or localhost, permission, and an open campaign tab. The GM can disable spectator access at any time.
- When the GM finishes the adventure, **Read the story** opens a public-narration recap for authorized viewers, with a Markdown download. The GM can export the full JSON audit, including private actions and rolls, from **Table access**. Share that export only with people who should see the complete table record.

## Deploy to a server

The deployment script targets a single Ubuntu server such as a Hetzner CX23-class instance. It builds the Go binary on your computer, uploads the release over SSH, installs Docker Engine and Compose if needed, and starts the app behind Caddy. If the new containers fail their health checks, it attempts to restore the previous release. Expect a brief interruption when the app container is replaced. [Docker’s Ubuntu installation instructions](https://docs.docker.com/engine/install/ubuntu/)

1. Create an Ubuntu server with your SSH public key and keep its public IP. Verify that `ssh root@YOUR_SERVER_IP` works.
2. Point a DNS name such as `play.example.com` at the server. Allow inbound SSH and TCP ports 80 and 443 so Caddy can provision HTTPS. [Caddy automatic HTTPS requirements](https://caddyserver.com/docs/automatic-https)
3. Run this from the project directory, replacing the IP and domain. Add `--ollama` on each deploy if you want the server to run Ollama and download the default model.

```sh
./deploy.sh setup YOUR_SERVER_IP play.example.com --ollama
```

Once DNS and HTTPS are ready, open your domain. To update the app, run `./deploy.sh deploy YOUR_SERVER_IP play.example.com --ollama` with the desired Ollama flag. Use `./deploy.sh status YOUR_SERVER_IP` or `./deploy.sh logs YOUR_SERVER_IP` to check the services. Run `./deploy.sh rollback YOUR_SERVER_IP` to switch back to the previous release. A rollback keeps the campaign data in place.

### Back up your game data

Locally, the database is a single JSON file at `data/adventures.json` by default. In deployment it is at `/opt/go-adventures/data/adventures.json`. Use one app process per database file. Keep a private copy outside the server, for example:

```sh
umask 077
ssh root@YOUR_SERVER_IP cat /opt/go-adventures/data/adventures.json > "adventures-$(date +%F).json"
```

## Verification

Run `go test ./...` for the HTTP integration test covering campaign setup, role access, Markdown import and export, play, dice and trigger audits, mocked Ollama, and persistence.

The Go entry point is in `app/`, with campaign logic in `app/adventure/`. Browser assets live in `web/` and are embedded in the binary. HTTP integration tests live in `test/`.

Run `golangci-lint run ./...` from the repository root.
