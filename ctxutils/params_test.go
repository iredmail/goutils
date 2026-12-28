package ctxutils

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParamEmail(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
		errBody string
	}{
		{name: "local-part 末尾星号", path: "/User*@Example.COM", want: "user*@example.com"},
		{name: "local-part 以星号开头", path: "/*User@Example.COM", wantErr: true, errBody: "INVALID_EMAIL_ADDRESS"},
	}

	app := fiber.New()
	app.Get("/:email", func(ctx *fiber.Ctx) error {
		addr, err := ParamEmail(ctx)
		if err != nil {
			return ctx.Status(fiber.StatusBadRequest).SendString(err.Error())
		}

		return ctx.SendString(addr)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, tt.path, nil))
			require.NoError(t, err)
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			if tt.wantErr {
				assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
				assert.Equal(t, tt.errBody, string(body))
				return
			}

			assert.Equal(t, fiber.StatusOK, resp.StatusCode)
			assert.Equal(t, tt.want, string(body))
		})
	}
}

func TestParamEmailWithoutExt(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
		errBody string
	}{
		{name: "local-part 末尾星号", path: "/User*+Ext@Example.COM", want: "user*@example.com"},
		{name: "local-part 以星号开头", path: "/*User+Ext@Example.COM", wantErr: true, errBody: "INVALID_EMAIL"},
	}

	app := fiber.New()
	app.Get("/:email", func(ctx *fiber.Ctx) error {
		addr, err := ParamEmailWithoutExt(ctx)
		if err != nil {
			return ctx.Status(fiber.StatusBadRequest).SendString(err.Error())
		}

		return ctx.SendString(addr)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, tt.path, nil))
			require.NoError(t, err)
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			if tt.wantErr {
				assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
				assert.Equal(t, tt.errBody, string(body))
				return
			}

			assert.Equal(t, fiber.StatusOK, resp.StatusCode)
			assert.Equal(t, tt.want, string(body))
		})
	}
}

func TestParamLowerString(t *testing.T) {
	app := fiber.New()
	handler := func(ctx *fiber.Ctx) error {
		isEmpty, value := ParamLowerString(ctx, "value")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	}
	app.Get("/", handler)
	app.Get("/:value", handler)
	app.Get("/default/value", func(ctx *fiber.Ctx) error {
		isEmpty, value := ParamLowerString(ctx, "", "Default VALUE")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})
	app.Get("/default/empty", func(ctx *fiber.Ctx) error {
		isEmpty, value := ParamLowerString(ctx, "")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})

	tests := []struct {
		name     string
		path     string
		wantBody string
	}{
		{name: "mixed case and escaped space", path: "/Hello%20WORLD", wantBody: `{"empty":false,"value":"hello world"}`},
		{name: "escaped percent and at sign", path: "/%2561Brief%40Example.COM", wantBody: `{"empty":false,"value":"%61brief@example.com"}`},
		{name: "whitespace only", path: "/%20%20", wantBody: `{"empty":true,"value":""}`},
		{name: "missing route value", path: "/", wantBody: `{"empty":true,"value":""}`},
		{name: "default value", path: "/default/value", wantBody: `{"empty":false,"value":"default value"}`},
		{name: "empty default value", path: "/default/empty", wantBody: `{"empty":true,"value":""}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, tt.path, nil))
			require.NoError(t, err)
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.JSONEq(t, tt.wantBody, string(body))
		})
	}
}
