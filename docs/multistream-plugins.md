# OBS multistream plugins

Looked at: [obs-multi-rtmp](https://github.com/sorayuki/obs-multi-rtmp) and
[Aitum Multistream](https://github.com/Aitum/obs-aitum-multistream), both
GPL-2.0. Their READMEs do not describe how outputs are sent, and **neither was
installed or tested**. What follows rests on how OBS output plugins work in
general.

**Do not combine them with this application for destinations that need the
delay.** An output added inside OBS goes from OBS straight to the platform. It
does not pass through the local buffer, so it is live, and stream sniping
protection does not cover it. The application cannot see such outputs and would
still report `protected` for its own.

Use the *Platforms* page instead: OBS encodes once and this application fans the
same stream out, with one queue and reconnection per destination.

[Restream](https://restream.io) and similar services receive one stream and
forward it. To keep the delay, add the service's server address and key as a
destination on the *Platforms* page; the delayed stream then goes to the service.
Pointing OBS at the service directly skips the delay. This was not tested with a
real account.

A plugin could be pointed at the local ingest, but the ingest accepts a single
publisher, so it brings no benefit.

Not covered: sending a different resolution or a vertical layout to one platform.
That needs a second encode in OBS and a second delay pipeline, which does not
exist.
