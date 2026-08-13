import type { TeamTask } from '../types/events';

export const TASK_FLOW_NODE_WIDTH = 258;
export const TASK_FLOW_NODE_HEIGHT = 166;
export const TASK_FLOW_COLUMN_GAP = 82;
export const TASK_FLOW_ROW_GAP = 34;

export type TeamTaskFlowNode = {
  task: TeamTask;
  level: number;
  x: number;
  y: number;
};

export type TeamTaskFlowEdge = {
  fromTaskId: string;
  toTaskId: string;
  kind: 'dependency' | 'breakdown';
};

export type TeamTaskFlowLayout = {
  nodes: TeamTaskFlowNode[];
  edges: TeamTaskFlowEdge[];
  width: number;
  height: number;
};

function taskOrder(left: TeamTask, right: TeamTask) {
  const created = new Date(left.createdAt).getTime() - new Date(right.createdAt).getTime();
  return created || left.id.localeCompare(right.id);
}

// buildTeamTaskFlowLayout 把一棵根任务及其依赖 DAG 排成稳定的从左到右任务流。
export function buildTeamTaskFlowLayout(input: TeamTask[]): TeamTaskFlowLayout {
  const tasks = input
    .filter((task) => task.status !== 'archived' && task.status !== 'cancelled')
    .sort(taskOrder);
  const byId = new Map(tasks.map((task) => [task.id, task]));
  const levelCache = new Map<string, number>();

  function resolveLevel(task: TeamTask, visiting = new Set<string>()): number {
    const cached = levelCache.get(task.id);
    if (cached !== undefined) return cached;
    if (visiting.has(task.id)) return 0;
    const nextVisiting = new Set(visiting).add(task.id);
    const dependencies = (task.dependencyTaskIds || []).map((id) => byId.get(id)).filter((item): item is TeamTask => Boolean(item));
    let level = 0;
    if (dependencies.length) {
      level = Math.max(...dependencies.map((dependency) => resolveLevel(dependency, nextVisiting))) + 1;
    } else if (task.parentTaskId) {
      const parent = byId.get(task.parentTaskId);
      level = parent ? resolveLevel(parent, nextVisiting) + 1 : 1;
    }
    levelCache.set(task.id, level);
    return level;
  }

  const columns = new Map<number, TeamTask[]>();
  for (const task of tasks) {
    const level = resolveLevel(task);
    columns.set(level, [...(columns.get(level) || []), task]);
  }
  const maxRows = Math.max(1, ...[...columns.values()].map((column) => column.length));
  const nodes: TeamTaskFlowNode[] = [];
  for (const [level, column] of [...columns.entries()].sort(([left], [right]) => left - right)) {
    const columnHeight = column.length * TASK_FLOW_NODE_HEIGHT + Math.max(0, column.length - 1) * TASK_FLOW_ROW_GAP;
    const offset = Math.max(24, 24 + (maxRows * (TASK_FLOW_NODE_HEIGHT + TASK_FLOW_ROW_GAP) - TASK_FLOW_ROW_GAP - columnHeight) / 2);
    column.forEach((task, index) => nodes.push({
      task,
      level,
      x: 28 + level * (TASK_FLOW_NODE_WIDTH + TASK_FLOW_COLUMN_GAP),
      y: offset + index * (TASK_FLOW_NODE_HEIGHT + TASK_FLOW_ROW_GAP),
    }));
  }

  const edges: TeamTaskFlowEdge[] = [];
  for (const task of tasks) {
    const dependencies = (task.dependencyTaskIds || []).filter((id) => byId.has(id));
    if (dependencies.length) {
      dependencies.forEach((dependencyID) => edges.push({ fromTaskId: dependencyID, toTaskId: task.id, kind: 'dependency' }));
    } else if (task.parentTaskId && byId.has(task.parentTaskId)) {
      edges.push({ fromTaskId: task.parentTaskId, toTaskId: task.id, kind: 'breakdown' });
    }
  }
  const maxLevel = Math.max(0, ...nodes.map((node) => node.level));
  return {
    nodes,
    edges,
    width: 56 + (maxLevel + 1) * TASK_FLOW_NODE_WIDTH + maxLevel * TASK_FLOW_COLUMN_GAP,
    height: 48 + maxRows * TASK_FLOW_NODE_HEIGHT + Math.max(0, maxRows - 1) * TASK_FLOW_ROW_GAP,
  };
}

export function unresolvedTaskDependencyIDs(task: TeamTask, tasks: TeamTask[]) {
  const byId = new Map(tasks.map((item) => [item.id, item]));
  return (task.dependencyTaskIds || []).filter((id) => {
    const dependency = byId.get(id);
    return dependency && dependency.status !== 'completed' && dependency.status !== 'archived';
  });
}
