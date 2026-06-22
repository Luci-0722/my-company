import officeSpritePathAliases from './officeSpritePathAliases.generated.json';

export const OFFICE_SPRITE_ASSET_VERSION = '20260622-assistant02-regenerated-legs';

const OFFICE_SPRITE_PATH_ALIASES = officeSpritePathAliases as Record<string, string>;

export function canonicalOfficeSpritePath(path: string) {
  let current = path;
  for (let index = 0; index < 8; index += 1) {
    const next = OFFICE_SPRITE_PATH_ALIASES[current];
    if (!next || next === current) return current;
    current = next;
  }
  return current;
}

export function versionedOfficeSpritePath(path: string) {
  return `${canonicalOfficeSpritePath(path)}?v=${OFFICE_SPRITE_ASSET_VERSION}`;
}

export function officeCharacterFrameState(key: string) {
  const rest = key.replace(/^character-[^-]+-\d+-/, '');
  if (rest.startsWith('walk-')) {
    return rest.split('-').slice(0, 2).join('-');
  }
  return rest.split('-')[0] || 'standing';
}

export function officeCharacterFramePath(key: string) {
  const match = key.match(/^character-([^-]+-\d+)-/);
  const appearance = match?.[1] || 'style-01';
  const state = officeCharacterFrameState(key);
  return `/assets/office-sprites/characters/${appearance}/${state}/${key}.png`;
}

export function officeCharacterStandingPath(appearance: string) {
  return `/assets/office-sprites/characters/${appearance}/standing/character-${appearance}-standing.png`;
}

export function officeCharacterPortraitPath(appearance: string) {
  return `/assets/office-sprites/character-bases/${appearance}.png`;
}

export function officeCharacterIdleFramePath(appearance: string, frame = '01') {
  return `/assets/office-sprites/characters/${appearance}/idle/character-${appearance}-idle-${frame}.png`;
}

export function workstationCompositePath(appearance: string, state: string) {
  return `/assets/office-sprites/workstations/${appearance}/composite/${state}/workstation-${appearance}-${state}.png`;
}

export function workstationDeskFrontPath(appearance: string) {
  return `/assets/office-sprites/workstations/${appearance}/desk/workstation-${appearance}-desk-front.png`;
}

export function workstationPersonPath(key: string) {
  const match = key.match(/^(style-\d+)-([a-z]+)(?:-\d+)?$/);
  const appearance = match?.[1] || 'style-01';
  const state = match?.[2] || 'idle';
  return `/assets/office-sprites/workstations/${appearance}/person/${state}/workstation-person-${key}.png`;
}

export function officeSpriteRootPath(fileName: string) {
  return `/assets/office-sprites/${fileName}`;
}
