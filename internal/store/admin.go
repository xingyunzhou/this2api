package store

import (
	"github.com/this2api/this2api/internal/model"
	"golang.org/x/crypto/bcrypt"
)

func CreateAdmin(username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	admin := &model.Admin{
		Username:     username,
		PasswordHash: string(hash),
	}
	return DB.Create(admin).Error
}

func GetAdminByUsername(username string) (*model.Admin, error) {
	var admin model.Admin
	err := DB.Where("username = ?", username).First(&admin).Error
	if err != nil {
		return nil, err
	}
	return &admin, nil
}

func VerifyAdminPassword(admin *model.Admin, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password))
	return err == nil
}

func UpdateAdminPassword(id uint, newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return DB.Model(&model.Admin{}).Where("id = ?", id).Update("password_hash", string(hash)).Error
}

func EnsureDefaultAdmin(password string) {
	var count int64
	DB.Model(&model.Admin{}).Count(&count)
	if count == 0 {
		_ = CreateAdmin("admin", password)
	}
}
