# wlcl

A Wayland client implementation in Go.

This is a fork of [codeberg.org/vyivel/wlcl](https://codeberg.org/vyivel/wlcl)
that keeps the module path `hazelnut.eclair.cafe/wlcl`, so a project uses it
through a `replace` directive:

```
replace hazelnut.eclair.cafe/wlcl => github.com/grunclepug/wlcl v1.1.3
```

It carries these fixes on top of upstream:

* **wl_fixed**: negative values are encoded and decoded as signed 24.8.
* **Request fds**: every fd passed to a request is closed once it is queued,
  including on error paths.
* **Message sizes**: an event header with a size below 8 bytes or beyond the
  read buffer closes the connection instead of panicking.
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
