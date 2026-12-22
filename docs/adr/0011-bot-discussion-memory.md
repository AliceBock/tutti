# ADR 0011 — Bot discussion memory and file access

Accepted · 2026-12-22

The same Bot can work across Handoff groups. Users want separate discussion
histories and memories while retaining the ability to request cross-project
file analysis.

Tutti scopes conversation reuse, references and memory retrieval to the
current discussion. A runtime must also prevent automatic recall from other
discussions. Evaluate these capabilities separately from execution permissions.

With Full Access, users can ask the Bot to read a specific file accessible
under the current authorization and operating system account. This does not
grant access to another group's history through Tutti. This design provides
logical separation of memory. It offers no filesystem security boundary
between groups sharing an operating system account.
