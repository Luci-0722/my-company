package domain

import "testing"

func TestAppearanceGenderManifestComesFromDirectorySource(t *testing.T) {
	if AppearanceGenderManifestSource() != "web/public/assets/office-sprites/appearance-genders" {
		t.Fatalf("形象性别分类必须来自目录 manifest，不能在代码里硬编码: %q", AppearanceGenderManifestSource())
	}
}

func TestAppearanceOptionsAreLoadedFromDirectoryManifest(t *testing.T) {
	if len(ExecutiveAssistantAppearances) == 0 {
		t.Fatal("助理形象列表应从目录 manifest 初始化")
	}
	if got := EmployeeAppearanceOptionsForGender(EmployeeRoleEmployee, "001", EmployeeGenderFemale); len(got) == 0 || got[0] != "style-02" {
		t.Fatalf("女性员工形象列表应从目录 manifest 初始化: %#v", got)
	}
}
