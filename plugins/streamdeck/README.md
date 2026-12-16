# Stream Deck plugin

Controls Live Delay Controller from an Elgato Stream Deck (keys, and the dials of
Stream Deck +). It talks only to the application on the same computer.

**Status:** built, validated and packaged with Elgato's CLI, and tested against
the real application with a *simulated* Stream Deck software. It has **not** been
tried with the Stream Deck application or physical hardware, and it is not on the
Marketplace.

## Using it

Requires Stream Deck 7.1 or newer on Windows.

1. Open `com.y4god957.livedelaycontroller.streamDeckPlugin`.
2. Drag an action from the *Live Delay Controller* category onto a key or dial.
3. Press **Pair**, compare the code in Live Delay Controller (Settings >
   Integrations) and approve. Tick **Sensitive** only if the deck should be able
   to remove protection or return to live.

Keys show an icon, a value and the state; the key text, icon and color can be
changed in the Property Inspector. A preset key whose preset was deleted says
`DELETED` and keeps its name until another is chosen. On Stream Deck +, turning
the dial of a preset action chooses and pressing applies. `UPDATE APP` or
`UPDATE PLUGIN` means the two versions do not match.

There are no ready-made profiles: Elgato only documents exporting them from the
Stream Deck application, which has not been available here.

Returning to live and removing protection need the key held. A key shows
`PROTECTED` only while the engine is enforcing the protected age.

## Building

    npm ci
    npm test        # build and simulated events against the real application
    npm run pack    # dist/*.streamDeckPlugin
