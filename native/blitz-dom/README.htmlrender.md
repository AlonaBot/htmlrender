# Pinned Blitz DOM source

Copied from DioxusLabs/blitz revision `c27b4ca14158dc457f35c78eb32b8c4fec906b7e`, `packages/blitz-dom`.

The standalone Cargo manifest expands upstream workspace values and keeps all companion crates at the same revision. The only DOM behavior patch retains resource errors and exposes `BaseDocument::take_resource_errors()`, so the bridge reports failed decoding with the original URL and error instead of returning an incomplete image. Upstream licenses are retained.
