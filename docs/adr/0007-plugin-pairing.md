# 0007. Plugins pair and receive their own scoped credential

## Status

Accepted, 2026-12-12.

## Context

A Stream Deck plugin needs a credential. The window's token can remove
protection and must not be handed out, and asking users to copy tokens between
programs is error prone.

## Decision

A plugin requests pairing on the local API and shows a code. The user approves
the request, with the scopes chosen, in the application window. The plugin
collects a scoped, revocable credential once, using a secret only it holds.
State is followed by long polling one endpoint.

## Consequences

No credential is typed or shipped. A process of the same Windows user can still
read the window's token; pairing does not claim to stop that.
