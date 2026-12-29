package ctxutils

import (
	"net/url"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
)

// invalidURLEncoding 是路径编码非法时返回给客户端的错误信息。
const invalidURLEncoding = "INVALID_URL_ENCODING"

// RejectInvalidPathEncoding 拒绝路径编码非法的请求，返回 HTTP 400，
// 错误信息是 INVALID_URL_ENCODING（应用自定义 ErrorHandler 时响应正文由它决定）：
// 原始请求路径里的非法或不完整百分号转义，以及解码后路径里的非法 UTF-8。
//
// Fiber 在 UnescapePath 下会原样保留非法转义，helper 收到的值与正确编码的
// 字面百分号序列完全相同，无法在参数层面拒绝，所以只能在解码前的原始路径上判断。
// 只检查路径，query 保持 Fiber 的解析语义。
// 必须配合 UnescapePath=true 使用：未启用时 Fiber 保留非 unreserved 字符的转义，
// 本中间件仍按解码后的路径判断，会拒绝 Fiber 本来接受的 %FF 之类请求。
//
// 必须在根路径注册且早于所有路由：
//
//	app.Use(ctxutils.RejectInvalidPathEncoding)
//
// 校验对象是 Fiber 路由用的原始路径：更早的中间件若直接改写 URI 路径
// （ctx.Req().URI().SetPath），校验会与路由脱钩。
func RejectInvalidPathEncoding(ctx fiber.Ctx) error {
	path := string(ctx.Req().URI().PathOriginal())
	if path == "" {
		return ctx.Next()
	}

	// Fiber 把非 / 开头的目标（例如 CONNECT 的 authority-form）加根后当路径路由。
	if path[0] != '/' {
		path = "/" + path
	}

	// 用 u.Path 而不是 ctx.Path()：后者已移除 "." 与 ".." 段，被移除段里的非法 UTF-8 会漏检。
	u, err := url.ParseRequestURI(path)
	if err != nil || !utf8.ValidString(u.Path) {
		return fiber.NewError(fiber.StatusBadRequest, invalidURLEncoding)
	}

	return ctx.Next()
}
