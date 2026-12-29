package ctxutils

import (
	"github.com/gofiber/fiber/v3"
)

// JSONError 返回表示 http 请求错误的 JSON 数据：
// {"_success": false, "_msg": "<具体错误原因>"}
func JSONError(ctx fiber.Ctx, err error) error {
	return ctx.JSON(fiber.Map{
		"_success": false,
		"_msg":     err.Error(),
	})
}

// JSONErrorMap 以 m 为响应对象返回失败 JSON，并可设置错误消息。
func JSONErrorMap(ctx fiber.Ctx, m fiber.Map, msg ...string) error {
	m["_success"] = false
	if len(msg) > 0 {
		m["_msg"] = msg[0]
	}

	return ctx.JSON(m)
}

// JSONErrorInvalidParamValue 返回参数校验失败的 JSON 响应。
func JSONErrorInvalidParamValue(ctx fiber.Ctx, param string, err error) error {
	return ctx.JSON(fiber.Map{
		"_success":   false,
		"_parameter": param,
		"_msg":       err.Error(),
	})
}

// JSONInternalServerError 返回内部服务器错误 JSON。
func JSONInternalServerError(ctx fiber.Ctx) error {
	return ctx.JSON(fiber.Map{
		"_success": false,
		"_msg":     "INTERNAL_SERVER_ERROR",
	})
}

// JSONErrorString 返回以 ecode 为错误消息的失败 JSON。
func JSONErrorString(ctx fiber.Ctx, ecode string) error {
	return ctx.JSON(fiber.Map{
		"_success": false,
		"_msg":     ecode,
	})
}

// JSONSuccess 返回表示 http 请求成功的 JSON 数据：
// {"_success": true, "_msg": ""}
func JSONSuccess(ctx fiber.Ctx) error {
	m := fiber.Map{
		"_success": true,
		"_msg":     "",
	}

	return ctx.JSON(m)
}

// JSONSuccessMsg 返回表示 http 请求成功的 JSON 数据。
//
//	{
//		"_success": true,
//		"_msg": msg,
//	}
func JSONSuccessMsg(ctx fiber.Ctx, msg string) error {
	m := fiber.Map{
		"_success": true,
		"_msg":     msg,
	}

	return ctx.JSON(m)
}

// JSONSuccessMap 返回表示 http 请求成功的 JSON 数据，m 的内容也将包含在 JSON 中。
//
//	{
//		"_success": true,
//		"_msg": "",
//		...
//	}
func JSONSuccessMap(ctx fiber.Ctx, m fiber.Map, msg ...string) error {
	m["_success"] = true
	if len(msg) > 0 {
		m["_msg"] = msg[0]
	}

	return ctx.JSON(m)
}

// JSONSuccessData 返回成功 JSON，并把 data 放入响应数据字段。
func JSONSuccessData(ctx fiber.Ctx, data any) error {
	return ctx.JSON(fiber.Map{
		"_success": true,
		"data":     data,
	})
}

// JSONIsDuplicate 返回目标已重复的 JSON 结果。
func JSONIsDuplicate(ctx fiber.Ctx) error {
	return ctx.JSON(fiber.Map{
		"_success":       true,
		"_is_duplicated": true,
		"_msg":           "Duplicate",
	})
}

// JSONIsNotDuplicate 返回目标未重复的 JSON 结果。
func JSONIsNotDuplicate(ctx fiber.Ctx) error {
	return ctx.JSON(fiber.Map{
		"_success":       true,
		"_is_duplicated": false,
		"_msg":           "",
	})
}
