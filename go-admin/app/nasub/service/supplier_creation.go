package service

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/service/dto"
)

type supplierAccountOptions struct {
	Password        string
	CostPrice       *float64
	SalePrice       *float64
	SupplierGroupID int
}

func validateSupplierCreationOptions(req dto.SupplierCreateReq) error {
	if req.SupplierGroupID < 0 {
		return ValidationError{errors.New("供应商归属组无效")}
	}
	if req.Password != "" && (!utf8.ValidString(req.Password) || len(req.Password) < 6 || len(req.Password) > 72) {
		return ValidationError{errors.New("密码须为 6 至 72 个 UTF-8 字节")}
	}
	for _, price := range []*float64{req.CostPrice, req.SalePrice} {
		if price == nil {
			continue
		}
		if math.IsNaN(*price) || math.IsInf(*price, 0) || *price < 0 || *price > 1e9 {
			return ValidationError{errors.New("成本价和销售价须为 0 至 1000000000 的数值，最多六位小数")}
		}
		decimal := strconv.FormatFloat(*price, 'f', -1, 64)
		if point := strings.IndexByte(decimal, '.'); point >= 0 && len(decimal)-point-1 > 6 {
			return ValidationError{errors.New("成本价和销售价最多六位小数")}
		}
	}
	return nil
}

// Always hash the raw input, even when a chosen password happens to look like
// a bcrypt hash. SysUser's hooks recognize this resulting hash and preserve it.
func supplierInitialPasswordHash(password string) (string, error) {
	if password == "" {
		password = adminmodels.DefaultAccountPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
