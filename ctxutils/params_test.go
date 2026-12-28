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
