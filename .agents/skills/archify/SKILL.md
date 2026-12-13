---
name: archify
description: Create local interactive architecture diagrams or workflow walkthroughs with the pinned Archify release when requested for Stresswire.
---

# Archify for Stresswire

Use Archify when the user requests it for a diagram or walkthrough. Trace the relevant paths in Stresswire source and verify the relationships before writing the diagram.

From the repository root, run `python3 scripts/install-archify.py` when the tool is missing. The installer prints the CLI path and verifies the upstream release checksum. Read `SKILL.md` in the installed package next to its `bin/` directory, then follow the relevant authoring reference for the requested artifact.

Set `ARCHIFY_UPDATE_CHECK_DISABLED=1` for Archify commands to keep diagram generation offline. Put sources and generated artifacts under `.archify/` unless the user requests a different destination. Use synthetic values and keep credentials and private data out of diagrams. External sharing and pull request attachments require explicit authorization.

See [engineering verification](../../../docs/verification.md) for prerequisites and the installation check.
