package store

import (
	"github.com/this2api/this2api/internal/model"
)

// GetModelAliases returns all model aliases.
func GetModelAliases() ([]model.ModelAlias, error) {
	var aliases []model.ModelAlias
	err := DB.Order("from_model").Find(&aliases).Error
	return aliases, err
}

// GetModelAliasMap returns aliases as a map for fast lookup.
func GetModelAliasMap() (map[string]string, error) {
	aliases, err := GetModelAliases()
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(aliases))
	for _, a := range aliases {
		m[a.FromModel] = a.ToModel
	}
	return m, nil
}

// CreateModelAlias creates a new model alias. Returns error if from_model already exists.
func CreateModelAlias(fromModel, toModel string) (*model.ModelAlias, error) {
	alias := model.ModelAlias{FromModel: fromModel, ToModel: toModel}
	err := DB.Create(&alias).Error
	return &alias, err
}

// UpdateModelAlias updates an existing alias by ID. Returns affected row count.
func UpdateModelAlias(id uint, fromModel, toModel string) (int64, error) {
	result := DB.Model(&model.ModelAlias{}).Where("id = ?", id).Updates(map[string]interface{}{
		"from_model": fromModel,
		"to_model":   toModel,
	})
	return result.RowsAffected, result.Error
}

// DeleteModelAlias deletes a model alias by ID. Returns affected row count.
func DeleteModelAlias(id uint) (int64, error) {
	result := DB.Delete(&model.ModelAlias{}, id)
	return result.RowsAffected, result.Error
}
