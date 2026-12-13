package connection

import (
	"fmt"

	"go-admin/app/nasub/service/newapi"
)

func buildPoolAPI(base, secret string, c ConnConfig) (newapi.PoolAPI, error) {
	switch c.DialectName() {
	case "newapi":
		if c.AuthMode == AuthBearer {
			if c.NewAPIUser <= 0 {
				return nil, fmt.Errorf("New-Api-User 须为正整数")
			}
			return newapi.NewBearerClient(base, secret, c.NewAPIUser), nil
		}
		return newapi.NewClient(base, secret), nil
	default:
		return nil, fmt.Errorf("未知站点类型 %q（支持：NewAPI）", c.Dialect)
	}
}
