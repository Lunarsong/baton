# Hotfix 62a

## What it does

- **`baton audit verify` reads a document's names as the server does (R485).** A save leaves out of a document's name index an operation it cites that does not exist (R336). The audit's doc_refs_match check ran without the server's list of operations, so it took such a name for one the index lacked, and failed. It now builds the same list before its checks. Nothing in the data changes.
- **No migration.**

## Checks

- **Building:** red first: a document citing an operation that does not exist failed the audit run without a server. A mutant that leaves the operations out fails it again.
- **The proof on a copy of a live server's data:** the audit failed with the build before the hotfix and passes with it; migrate has nothing to apply.
- **The full check** passed over runs 1 and 2, the second starting from the web build, with Playwright left out since the hotfix changes no page:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and the bundle's name scan;
  - every demo, both soaks, and find acceptance.

## Install

Installed as 16ca7430 at 2026-12-11 22:47 (no migration). The audit passes on the live data again.
