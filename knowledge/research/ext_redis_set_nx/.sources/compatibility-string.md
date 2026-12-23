---
url: https://www.dragonflydb.io/docs/command-reference/compatibility
title: Dragonfly API Compatibility
fetched: 2026-12-17
authority: official
---

Page states the table is command-surface compatibility (whether Dragonfly accepts a command and its documented options). Fully supported does not imply byte-for-byte identical behavior.

Verification line on this fetch: Dragonfly v2.2.0; Redis 8.6.4.

String family rows used here:

- SET — Partially supported. Missing: IFDEQ, IFDNE, IFEQ, IFNE.
- SETEX — Fully supported.
- SETNX — Fully supported.

NX and EX are not listed as missing SET flags.

MSETEX — Unsupported (String family). Older in-tree extract at ext_dragonfly_msetex/.sources/compatibility-string.md (fetched 2026-09-11, Dragonfly v1.40.0) did not list MSETEX at all; SET/SETNX rows matched this fetch.

This product pins docker.dragonflydb.io/dragonflydb/dragonfly:v1.40.2 (see ext_dragonfly_container-image).
