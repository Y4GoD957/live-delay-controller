# OBS setup

1. **Settings > Stream**: Service *Custom*, Server `rtmp://127.0.0.1:1935/live`,
   Stream Key: anything, for example `obs`.
2. **Settings > Output** (mode *Advanced*):
   - Encoder: H.264 (x264, AMD, NVIDIA or Intel). HEVC and AV1 do not work.
   - Rate control: CBR, at or below the lowest limit of your platforms
     (see [platform validation](platform-validation.md)).
   - Keyframe interval: **2 s**. Delay changes happen on keyframes.
   - Audio: AAC.
3. **Settings > Audio**: 48 kHz, stereo.
4. **Settings > Advanced > Stream Delay**: disabled.
5. In the application, add your platforms and type each stream key there.
6. *Start Streaming* in OBS.

Optional: enable *Tools > WebSocket Server Settings* and enter the password on
the application's *OBS* page to show the scene and use scene rules. The
application only reads from OBS.

Which encoders and sizes were actually tried is listed in
[compatibility](compatibility.md).
