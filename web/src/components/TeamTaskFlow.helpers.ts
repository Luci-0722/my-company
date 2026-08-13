import type { TeamTask } from '../types/events';

export const TASK_FLOW_NODE_WIDTH = 258;
export const TASK_FLOW_NODE_HEIGHT = 166;
export const TASK_FLOW_COLUMN_GAP = 82;
export const TASK_FLOW_ROW_GAP = 34;
export const TASK_FLOW_GROUP_GAP = 72;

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

  const rootID = (task: TeamTask) => {
    let current = task;
    const visited = new Set<string>();
    while (current.parentTaskId && byId.has(current.parentTaskId) && !visited.has(current.id)) {
      visited.add(current.id);
      current = byId.get(current.parentTaskId)!;
    }
    return current.id;
  };
  const groups = new Map<string, TeamTask[]>();
  for (const task of tasks) {
    const id = rootID(task);
    groups.set(id, [...(groups.get(id) || []), task]);
  }
  const nodes: TeamTaskFlowNode[] = [];
  let groupTop = 0;
  let maxGroupRows = 1;
  const orderedGroups = [...groups.values()].sort((left, right) => taskOrder(left[0], right[0]));
  for (const group of orderedGroups) {
    const columns = new Map<number, TeamTask[]>();
    for (const task of group) {
      const level = resolveLevel(task);
      columns.set(level, [...(columns.get(level) || []), task]);
    }
    const groupRows = Math.max(1, ...[...columns.values()].map((column) => column.length));
    maxGroupRows = Math.max(maxGroupRows, groupRows);
    const groupHeight = groupRows * TASK_FLOW_NODE_HEIGHT + Math.max(0, groupRows - 1) * TASK_FLOW_ROW_GAP;
    for (const [level, column] of [...columns.entries()].sort(([left], [right]) => left - right)) {
      column.forEach((task, index) => nodes.push({
        task,
        level,
        x: 28 + level * (TASK_FLOW_NODE_WIDTH + TASK_FLOW_COLUMN_GAP),
        y: 24 + groupTop + index * (TASK_FLOW_NODE_HEIGHT + TASK_FLOW_ROW_GAP),
      }));
    }
    groupTop += groupHeight + TASK_FLOW_GROUP_GAP;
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
    height: Math.max(48 + maxGroupRows * TASK_FLOW_NODE_HEIGHT, 24 + groupTop - TASK_FLOW_GROUP_GAP + 24),
  };
}

export function unresolvedTaskDependencyIDs(task: TeamTask, tasks: TeamTask[]) {
  const byId = new Map(tasks.map((item) => [item.id, item]));
  return (task.dependencyTaskIds || []).filter((id) => {
    const dependency = byId.get(id);
    return dependency && dependency.status !== 'completed' && dependency.status !== 'archived';
  });
}
