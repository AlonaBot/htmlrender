# Third-party sources

| Included source | Origin | License |
| --- | --- | --- |
| `native/blitz-c` | `xo/blitz-c`, revision `e60aa39a95e8465817926550de5eb21afe531f28` | [Original license](native/blitz-c/LICENSE); upstream manifest declares MIT OR Apache-2.0 |
| `native/blitz-dom` | DioxusLabs/blitz revision `c27b4ca14158dc457f35c78eb32b8c4fec906b7e`, with a resource-error accessor | [MIT](native/blitz-dom/LICENSE-MIT) OR [Apache-2.0](native/blitz-dom/LICENSE-APACHE) |
| `internal/blitznative` | `xo/blitz` v0.5.0, reduced Go/C ABI binding | [MIT](internal/blitznative/LICENSE) |
| `demo/fixtures/bundled/fonts/Roboto.ttf` | DioxusLabs/anyrender sample assets, revision `3e7fc16bc0223aaf0f053f1162b36146070e2f75` | [Apache-2.0](demo/fixtures/bundled/fonts/LICENSE.txt) |

The native source includes local changes for error propagation, resource timeouts, long-image dimensions, DPR rounding, and selector screenshots. Rust dependencies and their exact revisions are recorded in `native/blitz-c/Cargo.lock`. Go dependencies are recorded in the respective `go.mod` and `go.sum` files.
