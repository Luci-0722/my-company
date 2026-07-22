type Props = {
  onCreateEmployee: () => void;
};

export function TeamEmployeeEmptyState({ onCreateEmployee }: Props) {
  return (
    <section className="empty-team-employee-prompt" aria-label="空团队引导">
      <h2>这个团队还没有员工</h2>
      <p>先创建第一名员工。TA 会自动成为主管，之后可以继续招聘、分工和给团队成员发送消息。</p>
      <button type="button" onClick={onCreateEmployee}>创建第一名员工</button>
    </section>
  );
}
