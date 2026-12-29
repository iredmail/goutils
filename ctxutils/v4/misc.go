package ctxutils

import (
	"github.com/gofiber/fiber/v3"
)

// ReplyEmptyOK 返回 HTTP 200 和空响应体。
func ReplyEmptyOK(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).SendString("")
}

// RouteURI 返回命名路由的 URL，生成失败时返回根路径。
func RouteURI(ctx fiber.Ctx, name string, params fiber.Map) (uri string) {
	uri, err := ctx.GetRouteURL(name, params)
	if err != nil {
		uri = "/"
	}

	return uri
}
