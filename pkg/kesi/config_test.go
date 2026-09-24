package kesi

import "testing"

func TestUpdateYamlFile(t *testing.T) {
	updated, _, err := UpdateYamlFile("F:\\GTSIOT_Worksapce\\launcher\\Assets\\lite\\darwin-amd64\\lib\\service\\kesi\\configs\\config.yaml", map[string]string{
		"App.Gorm.DBType": "sqlite3",
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Log(updated)
}
