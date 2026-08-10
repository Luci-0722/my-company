package permissions

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestCompanyRolePolicyReminderScope(t *testing.T) {
	policy := CompanyRolePolicy{}
	employee := domain.Employee{ID: "employee-a", Role: domain.EmployeeRoleEmployee, ConversationID: "team-a"}
	teammate := domain.Employee{ID: "employee-b", Role: domain.EmployeeRoleEmployee, ConversationID: "team-a"}
	otherTeam := domain.Employee{ID: "employee-c", Role: domain.EmployeeRoleEmployee, ConversationID: "team-b"}
	leader := domain.Employee{ID: "leader-a", Role: domain.EmployeeRoleTeamLeader, ConversationID: "team-a"}
	assistant := domain.Employee{ID: "assistant", Role: domain.EmployeeRoleExecutiveAssistant, ConversationID: "company"}

	if !policy.CanManageReminderTarget(employee, employee) || policy.CanManageReminderTarget(employee, teammate) {
		t.Fatal("普通员工应当只能管理自己的提醒")
	}
	if !policy.CanManageReminderTarget(leader, employee) || !policy.CanManageReminderTarget(leader, teammate) || policy.CanManageReminderTarget(leader, otherTeam) {
		t.Fatal("负责人应当只能管理本团队提醒")
	}
	if !policy.CanManageReminderTarget(assistant, employee) || !policy.CanManageReminderTarget(assistant, otherTeam) {
		t.Fatal("董事长秘书应当可以管理全公司提醒")
	}
}
