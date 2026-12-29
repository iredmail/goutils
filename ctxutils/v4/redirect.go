package ctxutils

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func addQueryMark(uri string) (newURI string) {
	if i := strings.IndexByte(uri, '#'); i >= 0 {
		uri = uri[:i]
	}

	if strings.Contains(uri, "?") {
		return uri + "&"
	}

	return uri + "?"
}

// RedirectWithString 跳转到 uri，并把 msg 作为 URL 查询消息。
func RedirectWithString(ctx fiber.Ctx, uri, msg string) error {
	return ctx.Redirect().To(addQueryMark(uri) + "msg=" + url.QueryEscape(msg))
}

// RedirectWithError 跳转到 uri，并把非空错误作为 URL 查询消息。
func RedirectWithError(ctx fiber.Ctx, uri string, err error) error {
	if err != nil {
		return ctx.Redirect().To(addQueryMark(uri) + "msg=" + url.QueryEscape(err.Error()))
	}

	return ctx.Redirect().To(uri)
}
