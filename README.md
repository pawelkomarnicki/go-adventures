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

## UX considerations

The platform should work on a desktop and mobile devices (with HTML notifications for new events), in an asynchronous way using go channels. Make it responsive, clean to use but use a theme that feels adventure-like.