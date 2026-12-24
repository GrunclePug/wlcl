# wlcl

A Wayland client implementation in Go.

This is a fork of [codeberg.org/vyivel/wlcl](https://codeberg.org/vyivel/wlcl)
that keeps the module path `hazelnut.eclair.cafe/wlcl`, so a project uses it
through a `replace` directive:

```
replace hazelnut.eclair.cafe/wlcl => github.com/grunclepug/wlcl v1.1.4
```

It carries these fixes on top of upstream:

* **wl_fixed**: negative values are encoded and decoded as signed 24.8.
* **Request fds**: every fd passed to a request is closed once it is queued,
  including on error paths, and a repeated fd is closed only once. A failed
  dup drops the queued fds too.
* **Message sizes**: an event header with a size below 8 bytes closes the
  connection instead of panicking, and events up to the protocol's 64 KiB
  limit arrive whole however they are split across reads.
* **Event arrays**: a handler gets its own copy of an array, not a slice of the
  read buffer that the next read overwrites.
* **Connect**: the display name passed in is used instead of being ignored.
* **wlclgen**: generated event code no longer stores unused fds (staticcheck
  SA4006).

Discuss in [#eclairs on Libera.Chat](https://web.libera.chat/#eclairs).

## Installation

```sh
go get hazelnut.eclair.cafe/wlcl
```

## License

BSD-2-Clause

See `LICENSE` for more information.
