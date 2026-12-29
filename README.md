Util functions for Go development.

__NOTE__: It's for personal use, we don't accept feature requests and PRs.

- `ctxutils`: Util functions for [`gofiber`](https://gofiber.io) web framework,
  mostly `fiber.Ctx`.
- `ctxutils/v3`: Fiber v3 API with compatibility path unescaping in parameter helpers.
- `ctxutils/v4`: The corresponding Fiber v3 API for applications configured with
  `fiber.Config{UnescapePath: true}`. Fiber decodes path parameters once; v4
  validates and normalizes them without calling `url.PathUnescape` again.
  Without `UnescapePath`, Fiber decodes only the escapes of unreserved
  characters and keeps every other escape encoded, so the helpers validate
  those parameters as still encoded. Fiber decodes before routing, so
  `%2F` splits segments and `.` / `..` segments are removed: a named route
  parameter never contains `/`, while the greedy `*` and `+` parameters still
  do. Register `RejectInvalidPathEncoding` at the root before any route to
  reject malformed escapes and invalid UTF-8 with HTTP 400.
- `dnsutils`: Util functions for DNS queries.
- `emailutils`: Util functions for handling email addresses, domain names, etc.
- `i18n`: simple i18n support.
- `log`: Util functions for logging with [`slog`](https://github.com/phuslu/log)
- `respcode`: pre-defined short text as response / error code.
- `sqlutils`: Util functions with [`goqu`](https://github.com/doug-martin/goqu),
  for SQLite, MySQL, PostgreSQL.
- `sslcert`: Util functions for the builtin `autocert` package.
- `timeutils`: Util functions for time formatting and convert.
